package vsx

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
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The virtual class (R-VSX-031 to R-VSX-033): one gallery over its members. The virtual engine plans each request (the repository's
// patterns, the pin rules, the claims, the members the caller may read and fill) and caches the merge of one extension; the format says
// what each member holds of it and which member a version is taken from.
//
//	a lookup, a REST document, a hit of a search
//	   ─▶ Resolver.Metadata on api/<ns>/<ext> ─┬▶ local members: LocalDocument, from their rows
//	                                           └▶ remote members: their stored document; Merge reads their pages and their rows
//	      Merge: each version and platform once, from the first member in tier and position that holds it, less what the member's delivery
//	             rules and its minimum release age hold back
//	   ─▶ readVirtual (listing.go): the versions the caller's view keeps, the facts of the newest version's member ─▶ the answer every
//	      class renders, on the virtual's address
//	the .vsix                       ─▶ Resolver.Artifact, the walk of the tiers in the same order
//	a file beside it, a document, a member ─▶ fromMember: the member whose version the listing names, under that member's rules and wiki level
//	the search                      ─▶ virtualsearch.go; the control manifest ─▶ virtualcontrol.go
//	a publish                       ─▶ writeTarget: the deploy target, answered on the virtual's address

// resolvedFromHeader names the member that served a file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// virtualFacts are the descriptor's facts of the class virtual (R-VSX-001).
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// vholder is a member that holds an extension, with what it says of the extension.
type vholder struct {
	Member      string          `json:"member"`
	Namespace   string          `json:"namespace"`
	Name        string          `json:"name"`
	DisplayName string          `json:"displayName,omitempty"`
	Facts       json.RawMessage `json:"facts,omitempty"`
}

// ventry is a version for one platform with the member it comes from and that member's place in the resolution order. Cached says that a
// remote member stores the .vsix, which puts the entry in the second tier (R-REPO-019 step 6).
type ventry struct {
	Member   string       `json:"member"`
	Tier     formats.Tier `json:"tier"`
	Position int          `json:"position"`
	Cached   bool         `json:"cached,omitempty"`
	Row      rows.Version `json:"row"`
}

// vdoc is a local member's part and the merged document: what the merged-metadata cache keeps. It names no caller, so every caller of
// one plan shares it; what a caller may not see of it is left out when it is read (readVirtual).
type vdoc struct {
	// Holders are the members that hold the extension, in the resolution order.
	Holders []vholder `json:"holders"`
	// Entries are the versions, each platform's once, newest first.
	Entries []ventry `json:"entries"`
	// Refused names, for a version no entry lists, the first member whose delivery rules hold it back.
	Refused map[string]string `json:"refused,omitempty"`
}

func (x vdoc) encode() ([]byte, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vsx: a merged document does not encode", errs.WithCause(err))
	}
	return b, nil
}

func decodeVirtual(doc []byte) (vdoc, error) {
	var x vdoc
	if err := json.Unmarshal(doc, &x); err != nil {
		return vdoc{}, errs.E(errs.Internal, errs.CodeInternal, "vsx: a merged document does not decode", errs.WithCause(err))
	}
	return x, nil
}

// platformVersion names a version for one platform.
func platformVersion(v rows.Version) string { return v.Version + "/" + v.Platform }

// before reports whether a ranks before b: a local member's entries first, then the versions a remote member stores, then a remote
// member's others, each tier by position. The engine walks a .vsix's tiers in the same order, so the file comes from the member whose
// entry was served.
func (a ventry) before(b ventry) bool {
	rank := func(e ventry) formats.Tier {
		if e.Tier != formats.TierLocal && e.Cached {
			return formats.TierRemoteCached
		}
		return e.Tier
	}
	return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.Position, b.Position)) < 0
}

// add adds the versions of l a member holds; one without a version holds nothing.
func (x *vdoc) add(m ventry, l rows.Listed, cached func(rows.Version) bool) {
	if len(l.Versions) == 0 {
		return
	}
	x.Holders = append(x.Holders, vholder{
		Member: m.Member, Namespace: l.Namespace, Name: l.Name, DisplayName: l.DisplayName, Facts: json.RawMessage(l.Facts),
	})
	for _, v := range l.Versions {
		e := m
		e.Cached = cached(v)
		// The order comes from the version itself, and which page lists it and when it was first seen are the member's own.
		v.SortKey, v.Page, v.SeenAt = nil, "", time.Time{}
		e.Row = v
		x.Entries = append(x.Entries, e)
	}
}

// Strategy: an extension's document is merged over every member. A key is the first member's that has it; no other path is asked for a
// document of the virtual.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if _, ok := parseDocument(p.Path); ok && !p.Folder {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix is the folder of an extension's files, by which the engine finds the versions a remote member stores.
func (virtualAdapter) ArtifactPrefix(name string) string {
	ns, ext, _ := strings.Cut(name, ".")
	return extension{ns: ns, name: ext}.document() + "/"
}

// LocalDocument renders a local member's part from its rows (R-ARCH-015): every version with a live .vsix, whoever asks. The revision is
// read before the rows, so that a commit between the two makes the cached merge a miss. A local member has no other document.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	e, ok := parseDocument(p.Path)
	if !ok {
		return nil, 0, false, nil
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return nil, 0, false, err
	}
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, e.id())
	if err != nil {
		return nil, 0, false, err
	}
	rev := revs[member.ID]
	ls, err := st.Extensions(ctx, nil, member.ID, []string{e.id()})
	if err != nil || len(ls) == 0 || len(ls[0].Versions) == 0 {
		return nil, rev, false, err
	}
	var x vdoc
	x.add(ventry{Member: member.Name.String(), Tier: formats.TierLocal}, ls[0], func(rows.Version) bool { return false })
	doc, err := x.encode()
	return doc, rev, err == nil, err
}

// Merge takes each version of each platform from the first member that holds it (R-VSX-031, Q-VSX-30, R-REPO-020). A remote member's
// part is what the remote itself would list (remotePart). A remote member that cannot be read is left out, with the versions it stores
// still listed (ADR-325, Q-REPO-500). Where the delivery rules of the members leave no version, the first such member's refusal is the
// answer (R-REPO-019 step 7).
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	e, ok := parseDocument(p.Path)
	if !ok {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "vsx: the path is no extension's document")
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return formats.MergeResult{}, err
	}
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(a, b formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	var res formats.MergeResult
	all := vdoc{Refused: map[string]string{}}
	var refusal error
	for _, d := range ordered {
		if d.Tier == formats.TierLocal {
			part, err := decodeVirtual(d.Doc)
			if err != nil {
				return formats.MergeResult{}, err
			}
			for i := range part.Entries {
				part.Entries[i].Position = d.Position
			}
			all.Holders, all.Entries = append(all.Holders, part.Holders...), append(all.Entries, part.Entries...)
			continue
		}
		part, err := readRemotePart(ctx, rq, st, e, d)
		if err != nil {
			return formats.MergeResult{}, err
		}
		if part.cause != nil {
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: part.cause, Held: len(part.listed.Versions) > 0})
		}
		all.add(ventry{Member: d.Member.Name.String(), Tier: d.Tier, Position: d.Position}, part.listed, part.stored)
		for _, v := range part.refused {
			if all.Refused[v] == "" {
				all.Refused[v] = d.Member.Name.String()
			}
		}
		if refusal == nil && len(part.refused) > 0 {
			refusal = part.rules.Refusal(rq, e.id())
		}
	}
	if len(all.Entries) == 0 && len(res.LeftOut) == 0 && refusal != nil {
		return formats.MergeResult{}, refusal
	}
	all.Entries = firstPerPlatform(all.Entries)
	for _, v := range all.Entries {
		delete(all.Refused, v.Row.Version)
	}
	res.Doc, err = all.encode()
	return res, err
}

// firstPerPlatform keeps the entry of the lowest rank of each version and platform, newest first.
func firstPerPlatform(all []ventry) []ventry {
	best := map[string]ventry{}
	for _, e := range all {
		k := platformVersion(e.Row)
		if b, ok := best[k]; !ok || e.before(b) {
			best[k] = e
		}
	}
	out := make([]ventry, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b ventry) int { return newestFirst(a.Row, b.Row) })
	return out
}

// remotePart is what a remote member contributes to a merge: the extension with the versions it lets through, the ones its delivery
// rules refuse, and the failure it is left out for.
type remotePart struct {
	listed  rows.Listed
	stored  func(rows.Version) bool
	refused []string
	rules   *formats.MemberRules
	cause   error
}

// readRemotePart reads a remote member as the remote itself is read: its pages through its engine, which write its rows, then the rows
// (R-VSX-013). It leaves out what the member's delivery rules and its minimum release age hold back (R-VSX-033, Q-VSX-33), and, for a
// caller who may not fill the member and for a member that cannot be read, every version whose .vsix is not stored (R-AUTHZ-008). A member
// of whose pages the object store took none and whose rows name no version is left out for that.
func readRemotePart(ctx context.Context, rq *formats.Request, st Store, e extension, d formats.MemberDocument) (remotePart, error) {
	part := remotePart{stored: func(rows.Version) bool { return false }}
	mrq, err := memberRequest(rq, d.Member.Name.String())
	if mrq == nil || err != nil {
		return part, err
	}
	if d.Restricted {
		c := *mrq
		c.CacheView = true
		mrq = &c
	}
	var missing error
	if _, err = readObject(e, d.Doc); err == nil {
		err = eachPage(e, func(p string) ([]byte, bool, error) {
			doc, err := mrq.Host.Remote().Metadata(ctx, mrq, formats.Path{Path: p}, "")
			if errs.KindOf(err) == errs.NotFound {
				return nil, false, nil // a page the member may not fetch now is not stored; its rows say what it knows
			}
			if err != nil {
				return nil, false, err
			}
			missing = cmp.Or(missing, doc.RowsMissing())
			return bytesOf(ctx, doc)
		}, func(upstreamObject) bool { return false })
	}
	switch {
	case formats.LeavesOut(ctx, d, err):
		part.cause = err
	case err != nil:
		return part, err
	}
	ls, err := st.Extensions(ctx, nil, d.Member.ID, []string{e.id()})
	if err == nil && (len(ls) == 0 || len(ls[0].Versions) == 0) {
		part.cause = cmp.Or(part.cause, missing)
	}
	if err != nil || len(ls) == 0 {
		return part, err
	}
	part.rules = formats.MemberDelivery(rq, d.Member)
	part.stored = storedIn(ls[0], d.CachedVersions)
	aged := versionFilter(mrq)
	part.listed.Extension = ls[0].Extension
	for _, v := range ls[0].Versions {
		switch {
		case part.rules != nil && !part.rules.Set.Decide(e.id(), v.Version).Delivered:
			part.refused = append(part.refused, v.Version)
		case !aged(e.id(), v), (d.Restricted || part.cause != nil) && !part.stored(v):
		default:
			part.listed.Versions = append(part.listed.Versions, v)
		}
	}
	return part, nil
}

// storedIn tells the versions and platforms of l whose .vsix the remote stores: those whose row names the documents of a .vsix, or, of a
// version no row names any of, those the engine found stored.
func storedIn(l rows.Listed, cached map[string]bool) func(rows.Version) bool {
	named := map[string]bool{}
	for _, v := range l.Versions {
		if len(v.Assets) > 0 {
			named[v.Version] = true
		}
	}
	return func(v rows.Version) bool { return len(v.Assets) > 0 || !named[v.Version] && cached[v.Version] }
}

// memberRequest is the request made for the member of the virtual repository called name; nil where the repository has none.
func memberRequest(rq *formats.Request, name string) (*formats.Request, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name.String() == name {
			return rq.Member(&m)
		}
	}
	return nil, nil
}

// fromMember answers a file of a version through the member whose version the virtual lists, as that member answers it: its rules, its
// release age and its wiki level decide (R-AUTHZ-034, R-VSX-033).
func (f *Format) fromMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location, kind rules.RefusalKind, serve func(mrq *formats.Request) error) error {
	if err := readable(ctx, rq, l, kind); err != nil {
		return err
	}
	x, err := readVirtual(ctx, rq, l.ext)
	if err != nil {
		return err
	}
	from, ok := x.from[platformVersion(rows.Version{Version: l.version, Platform: string(l.platform)})]
	if !ok {
		return x.missing(rq, l.version, kind, "file "+l.fileName())
	}
	mrq, err := memberRequest(rq, from)
	if err != nil {
		return err
	}
	if mrq == nil {
		return notFound("file " + l.fileName())
	}
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, from)
	}
	if err := serve(mrq); err != nil {
		w.Header().Del(resolvedFromHeader)
		return err
	}
	return nil
}

// serveVirtualVSIX answers a .vsix through a virtual repository: the engine's walk of the tiers, whose order is the merge's. A HEAD is a
// probe of the member that serves it (R-REPO-065).
func (f *Format) serveVirtualVSIX(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	p := formats.Path{Path: l.stored()}
	if err := rq.Host.Resolver().Artifact(ctx, rq, p, f.Classify(p), immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: l.ext.id(), Version: l.version, Files: []formats.Path{p}})
	}
	return nil
}

// serveVirtualKey answers a key of the first remote member that has it (R-VSX-015).
func (f *Format) serveVirtualKey(ctx context.Context, rq *formats.Request, w http.ResponseWriter, id string) error {
	p := formats.Path{Path: keyPath(id)}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, f.Classify(p), "")
	if errs.KindOf(err) == errs.NotFound {
		return notFound("key " + id)
	}
	if err != nil {
		return err
	}
	if m.CacheStatus != "" {
		w.Header().Set("Cache-Status", m.CacheStatus)
	}
	return writeFile(rq, w, m.Bytes, etagOf(m.Bytes), mediaPEM)
}

// writeTarget is the request a publish acts on (R-VSX-032, R-REPO-021): the request's own for a local repository, and for a virtual
// repository one made for its deploy target, decided there as a write to it is. A virtual repository without a target answers 405
// no_deploy_target.
func writeTarget(ctx context.Context, rq *formats.Request) (*formats.Request, error) {
	if rq.RepoRef().Class != formats.Virtual {
		return rq, nil
	}
	target, err := rq.Host.Resolver().DeployTarget(ctx, rq)
	if err != nil {
		return nil, err
	}
	return rq.WriteTarget(target), nil
}
