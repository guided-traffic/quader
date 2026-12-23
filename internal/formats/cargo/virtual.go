package cargo

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The virtual class (formats/cargo.md R-CARGO-019, R-CARGO-020, Q-CARGO-20). The virtual engine plans a request (the repository's
// patterns, the pin rules, the claims, the members each caller may read and fill) and caches the merge of one index file; Cargo gives a
// local member's lines from its rows, the merge by version, and decides the spelling over the merges of the name's spellings.
//
//	GET ac/me/acme_core ──▶ the engine: plan (claims first) ──▶ local members: LocalDocument (the rows of that spelling)
//	                                                       └─▶ remote members: the stored upstream file (+ held lines, rules, populate right)
//	                       Merge: each version from the first member in (tier, position), a remote's stored version in the cached tier
//	                       the handler: the same for acme-core; the spelling of the first member wins (Q-CARGO-54), else 404
//	                                    the lines each member lets the caller read ──▶ the index file
//	GET crates/…/…-<v>.crate ──▶ the engine's walk of the tiers in the same order: the member whose line was served
//	PUT api/v1/crates/new, DELETE …/yank, PUT …/unyank ──▶ the deploy target (writeTarget, R-CARGO-020)
//	GET api/v1/crates?q= ──▶ each member's search in resolution order, a name once (virtualSearch)

// virtualFacts are the descriptor's facts of the class virtual (R-CARGO-019); priority members and claims are the local class's facts.
func virtualFacts(d *formats.Descriptor) {
	d.Classes = append(d.Classes, formats.Virtual)
}

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{f: f} }

type virtualAdapter struct{ f *Format }

var _ formats.VirtualAdapter = virtualAdapter{}

// vline is one line of a member's part and of a merged index file: the line as its member serves it, the crate's spelling and the version
// as the line names them, and the member it comes from with its place in the resolution order. Cached says that a remote member stores
// the version's .crate, which puts the line in the second tier (R-REPO-019 step 6).
type vline struct {
	Member   string       `json:"member"`
	Tier     formats.Tier `json:"tier"`
	Position int          `json:"position"`
	Cached   bool         `json:"cached,omitempty"`
	Name     string       `json:"name"`
	Vers     string       `json:"vers"`
	Line     string       `json:"line"`
}

// rank is the line's place in the per-version source rule: a local member's lines first, then a remote member's stored versions, then a
// remote member's other lines, each tier by the members' positions. The engine walks a .crate's tiers in the same order, so the .crate
// comes from the member whose line was served.
func (l vline) rank() (formats.Tier, int) {
	if l.Tier != formats.TierLocal && l.Cached {
		return formats.TierRemoteCached, l.Position
	}
	return l.Tier, l.Position
}

// vindex is a local member's part and the merged index file: the document the merged-metadata cache keeps. It names no caller, so every
// caller of one plan shares it; the handler leaves out what a caller may not read in the member a line comes from.
type vindex struct {
	Lines []vline `json:"lines"`
}

func (x vindex) encode() ([]byte, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return b, nil
}

func decodeIndex(doc []byte) (vindex, error) {
	var x vindex
	if err := json.Unmarshal(doc, &x); err != nil {
		return vindex{}, errs.E(errs.Internal, errs.CodeInternal, "A merged index file of the Cargo format does not decode.", errs.WithCause(err))
	}
	return x, nil
}

// Strategy: a crate's index file is merged over every member (R-CARGO-019). config.json is the virtual's own, a .crate the engine's walk of
// the tiers and the search the handler's union, so no other path is asked for a document.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if isIndexPath(p.Path) {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix is "": a .crate lies below the folder of its line's spelling (crates/Acme_Core/), which the canonical name does not
// name, so the merge reads a remote member's stored versions from its version rows instead (memberPart).
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

// LocalDocument renders a local member's part from its rows (R-ARCH-015): the live lines of the crate in the order of their publishes,
// when the member holds the crate in the spelling the path names; a crate held in another spelling is that spelling's index file
// (Q-CARGO-54). The revision is the crate's package row's, read before the rows, and 0 for a crate the member never held.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	lname, ok := names.ParseIndexPath(p.Path)
	if !ok {
		return nil, 0, false, errs.E(errs.Internal, errs.CodeInternal, "The path is no index file of the Cargo format.")
	}
	canonical := names.Canonical(lname)
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, 0, false, err
	}
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, canonical)
	if err != nil {
		return nil, 0, false, err
	}
	rev := revs[member.ID]
	lines, err := st.Lines(ctx, nil, member.ID, canonical)
	if err != nil {
		return nil, 0, false, err
	}
	var x vindex
	for _, l := range lines {
		if strings.ToLower(l.Name) == lname {
			x.Lines = append(x.Lines, vline{Member: member.Name.String(), Tier: formats.TierLocal, Name: l.Name, Vers: l.Version, Line: string(l.Line)})
		}
	}
	if len(x.Lines) == 0 {
		return nil, rev, false, nil
	}
	doc, err := x.encode()
	return doc, rev, err == nil, err
}

// Merge takes each version from the first member that has it (R-CARGO-019, R-REPO-020): a local member's line first, then a remote
// member's line of a version it stores, then a remote member's other lines, each tier by position; build metadata does not tell two
// versions apart (R-CARGO-005). The lines are listed in the members' resolution order and each member's own order. A remote member's part
// is its stored upstream file, a line Quader cannot read left out (Q-CARGO-49), with the lines of the versions it holds that the file no
// longer lists (Q-CARGO-18), less the versions its delivery rules hold back (R-CUR-003) and, for a caller who may not fill it, the
// versions it does not store (R-AUTHZ-008). A remote member whose file cannot be read is left out with the versions it holds still listed
// (ADR-325, Q-REPO-500).
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	lname, ok := names.ParseIndexPath(p.Path)
	if !ok {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The path is no merged document of the Cargo format.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return formats.MergeResult{}, err
	}
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(x, y formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(x.Tier, y.Tier), cmp.Compare(x.Position, y.Position))
	})
	m := readMeter(ctx)
	defer m.Release()
	var res formats.MergeResult
	var all []vline
	for _, d := range ordered {
		part, err := memberPart(ctx, m, rq, st, lname, d)
		if err != nil {
			return formats.MergeResult{}, err
		}
		if part.cause != nil {
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: part.cause, Held: len(part.lines) > 0})
		}
		all = append(all, part.lines...)
	}
	doc, err := vindex{Lines: firstPerVersion(firstSpelling(all))}.encode()
	if err != nil {
		return formats.MergeResult{}, err
	}
	res.Doc = doc
	return res, nil
}

// part is one member's lines as the merge takes them; cause is the failure a remote member whose file cannot be read is left out for,
// and its lines are then the ones it holds.
type part struct {
	lines []vline
	cause error
}

// memberPart reads one member's part, a remote member's charged to m.
func memberPart(ctx context.Context, m *workmem.Meter, rq *formats.Request, st Store, lname string, d formats.MemberDocument) (part, error) {
	key := d.Member.Name.String()
	if d.Tier == formats.TierLocal {
		x, err := decodeIndex(d.Doc)
		if err != nil {
			return part{}, err
		}
		for i := range x.Lines {
			x.Lines[i].Member, x.Lines[i].Tier, x.Lines[i].Position = key, formats.TierLocal, d.Position
		}
		return part{lines: x.Lines}, nil
	}
	canonical := names.Canonical(lname)
	up, err := readIndex(m, d.Doc, lname)
	var cause error
	switch {
	case formats.LeavesOut(ctx, d, err):
		cause, up = err, nil
	case err != nil:
		return part{}, err
	}
	held, err := st.Lines(ctx, nil, d.Member.ID, canonical)
	if err != nil {
		return part{}, err
	}
	// What a remote member stores is its rows' versions; the engine's cached versions are the kit's and any listing's besides.
	stored := make(map[string]bool, len(held)+len(d.CachedVersions))
	for _, h := range held {
		stored[semver.Canon(h.Version)] = true
	}
	for v := range d.CachedVersions {
		stored[semver.Canon(v)] = true
	}
	rules := formats.MemberDelivery(rq, d.Member)
	var out []vline
	for _, l := range appendHeld(up, held, lname) {
		switch {
		case rules != nil && !rules.Set.Decide(canonical, l.vers).Delivered:
			continue
		case d.Restricted && !stored[l.versionCanon]:
			continue
		}
		out = append(out, vline{
			Member: key, Tier: d.Tier, Position: d.Position, Cached: stored[l.versionCanon], Name: l.name, Vers: l.vers, Line: string(l.raw) + "\n",
		})
	}
	return part{lines: out, cause: cause}, nil
}

// firstSpelling keeps the lines of the spelling of the line of the lowest rank: two members that hold a crate in spellings of one index
// file, such as Acme_Core and acme_core, serve the first member's (R-CARGO-019, H-4065).
func firstSpelling(all []vline) []vline {
	if len(all) == 0 {
		return all
	}
	name := all[lead(all)].Name
	return slices.DeleteFunc(all, func(l vline) bool { return l.Name != name })
}

// lead is the index of the line of the lowest rank, the first of several; ls is not empty.
func lead(ls []vline) int {
	first := 0
	for i, l := range ls[1:] {
		if before(l, ls[first]) {
			first = i + 1
		}
	}
	return first
}

// before reports whether a ranks before b in the resolution order.
func before(a, b vline) bool {
	ta, pa := a.rank()
	tb, pb := b.rank()
	return cmp.Or(cmp.Compare(ta, tb), cmp.Compare(pa, pb)) < 0
}

// firstPerVersion keeps, of the lines of the members in resolution order, each version's line of the lowest rank: the lines keep their
// order.
func firstPerVersion(all []vline) []vline {
	best := map[string]int{}
	for i, l := range all {
		vc := semver.Canon(l.Vers)
		j, ok := best[vc]
		if !ok {
			best[vc] = i
			continue
		}
		if before(l, all[j]) {
			best[vc] = i
		}
	}
	out := make([]vline, 0, len(best))
	for i, l := range all {
		if best[semver.Canon(l.Vers)] == i {
			out = append(out, l)
		}
	}
	return out
}

// handleVirtualIndex is GET and HEAD of a virtual's `<dir>/<lname>` (R-CARGO-019): the merge of the name's spelling the first member
// holds (virtualLines), less the lines the caller may not read in the member each comes from (R-AUTHZ-009) and the versions the endpoint
// hides. A crate no member holds in this spelling, and one of which nothing is left, is 404, which sends Cargo to the other spellings.
func (f *Format) handleVirtualIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	canonical, lname := rq.Params.Get(paramName), rq.Params.Get(paramCrate)
	target := formats.Target{Package: canonical, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	lines, status, err := f.virtualLines(ctx, rq, lname)
	if err != nil {
		return err
	}
	keep, err := virtualReadable(ctx, rq, canonical, lines)
	if err != nil {
		return err
	}
	var body strings.Builder
	for i, l := range lines {
		if keep[i] {
			body.WriteString(l.Line)
		}
	}
	if status != "" {
		w.Header().Set("Cache-Status", status)
	}
	if body.Len() == 0 {
		return notFound("crate " + lname)
	}
	return writeDoc(w, rq, mediaIndex, []byte(body.String()), time.Time{})
}

// virtualLines are the merged lines of the index file lname and the merge's Cache-Status (R-CARGO-019, Q-CARGO-54). A canonical name
// has up to three spellings, of which Cargo asks the one Cargo.toml names first; the file of a spelling lists only that spelling's lines.
// The spelling of the first member in the resolution order is the crate's: when the file asked lists lines, the merges of the other
// spellings are read too, as the shadowing check reads them (Q-CARGO-52), and a spelling an earlier member holds leaves the file asked
// empty, a 404. A merge of another spelling that fails is left out and makes the answer partial.
func (f *Format) virtualLines(ctx context.Context, rq *formats.Request, lname string) ([]vline, string, error) {
	asked, status, err := f.virtualMerge(ctx, rq, lname, true)
	if err != nil {
		return nil, "", err
	}
	if len(asked) == 0 {
		return nil, status, nil
	}
	head := asked[lead(asked)]
	for _, other := range spellings(lname)[1:] {
		if names.Valid(other) != nil {
			continue
		}
		ls, st, err := f.virtualMerge(ctx, rq, other, false)
		switch {
		case err == nil:
		case errs.IsMemberFailure(err) && ctx.Err() == nil:
			status = partialStatus
			continue
		default:
			return nil, "", err
		}
		if strings.Contains(st, "detail=partial") {
			status = st
		}
		if len(ls) == 0 {
			continue
		}
		if before(ls[lead(ls)], head) {
			return nil, status, nil
		}
	}
	return asked, status, nil
}

// partialStatus is the Cache-Status of an answer a merge left a member out of (R-REPO-020).
const partialStatus = "quader; detail=partial"

// virtualMerge is the engine's merge of the index file of one spelling, its lines and its Cache-Status. The 404 of the spelling asked is
// the answer, with the plan's sentence (R-REPO-072); another spelling no member holds has no line.
func (f *Format) virtualMerge(ctx context.Context, rq *formats.Request, lname string, asked bool) ([]vline, string, error) {
	p := formats.Path{Path: names.IndexPath(lname)}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, f.Classify(p), "")
	switch {
	case err == nil:
	case !asked && (errs.KindOf(err) == errs.NotFound || errs.IsRuleRefusal(err)):
		return nil, "", nil
	default:
		return nil, "", err
	}
	x, err := decodeIndex(m.Bytes)
	if err != nil {
		return nil, "", err
	}
	return x.Lines, m.CacheStatus, nil
}

// virtualReadable reports, for each merged line, whether the caller may read it in the member it comes from (R-AUTHZ-005, R-AUTHZ-009):
// a grant's pattern on a member decides that member's lines, whatever another member allows, and the endpoint's view hides a version
// (R-EP-018). A line of a member the repository no longer has is left out.
func virtualReadable(ctx context.Context, rq *formats.Request, canonical string, lines []vline) ([]bool, error) {
	byMember := map[string][]int{}
	var order []string
	for i, l := range lines {
		if _, ok := byMember[l.Member]; !ok {
			order = append(order, l.Member)
		}
		byMember[l.Member] = append(byMember[l.Member], i)
	}
	keep := make([]bool, len(lines))
	for _, key := range order {
		mrq, ok, err := memberRequest(rq, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		idx := byMember[key]
		vs := make([]listed, len(idx))
		for j, i := range idx {
			vs[j] = listed{canonical: canonical, name: lines[i].Name, version: lines[i].Vers}
		}
		ok2, err := readable(ctx, mrq, vs, false)
		if err != nil {
			return nil, err
		}
		for j, i := range idx {
			keep[i] = ok2[j]
		}
	}
	return keep, nil
}

// memberRequest is the request made for the member of the virtual repository whose key is key; ok is false for a key that names none of
// its members.
func memberRequest(rq *formats.Request, key string) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name.String() == key {
			mrq, err := rq.Member(&m)
			return mrq, err == nil, err
		}
	}
	return nil, false, nil
}

// handleVirtualCrate answers a .crate through a virtual repository (R-CARGO-019): the engine's walk of the tiers in the order the merge
// takes a version's line (a local member's item, a remote member's stored .crate, a fetch through a remote member), so the .crate comes from
// the member whose line the index file served and its bytes are that line's cksum. A HEAD is a probe of the member that serves it
// (R-REPO-065).
func (f *Format) handleVirtualCrate(ctx context.Context, rq *formats.Request, w http.ResponseWriter, v string) error {
	if err := rq.Host.Resolver().Artifact(ctx, rq, rq.Path, f.Classify(rq.Path), immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: rq.Params.Get(paramName), Version: v, Files: []formats.Path{rq.Path}})
	}
	return nil
}

// writeTarget is the request a publish, a yank and an unyank act on (R-CARGO-020, R-REPO-021): the request's own for a local repository,
// and for a virtual repository a request made for its deploy target, decided on the target as a write to it is (Q-ARCH-252). A virtual
// repository without a target answers 405 no_deploy_target.
func writeTarget(ctx context.Context, rq *formats.Request) (*formats.Request, error) {
	if rq.Repo.Class != formats.Virtual {
		return rq, nil
	}
	target, err := rq.Host.Resolver().DeployTarget(ctx, rq)
	if err != nil {
		return nil, err
	}
	return rq.WriteTarget(target), nil
}
