package pub

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The virtual class (formats/pub.md R-PUB-018, R-PUB-019, Q-PUB-25). The virtual engine plans a request (the repository's patterns, the pin
// rules, the claims, the members each caller may read and fill) and caches the merge of one package's listing; pub gives a local
// member's part from its rows, a remote member's from its stored upstream listing and the versions it holds, and the merge by version.
//
//	GET api/packages/<name> ──▶ the engine: plan (claims first) ──▶ local members: LocalDocument (the rows)
//	                                                           └─▶ remote members: the stored upstream listing (+ held versions, rules, fill right)
//	                            Merge: each version from the first member in (tier, position), a remote's stored version in the cached tier
//	                            virtualListingOf: the versions each member lets the caller read, archive_url on the virtual ──▶ renderServed:
//	                            latest over the union, Quader's advisoriesUpdated
//	GET packages/<name>/versions/<v>.tar.gz ──▶ the engine's walk of the tiers in the same order: the member whose entry was served
//	versions/new, upload, finalize ──▶ the deploy target (writeTarget), answered with the virtual's own addresses

// virtualFacts are the descriptor's facts of the class virtual (R-PUB-001); priority members and claims are the local class's facts.
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// ventry is one version of a member's part and of a merged listing: the version's object without its archive_url, which is the request's
// to build, and the member it comes from with its place in the resolution order. Cached says that a remote member stores the archive,
// which puts the entry in the second tier (R-REPO-019 step 6).
type ventry struct {
	Member    string          `json:"member"`
	Tier      formats.Tier    `json:"tier"`
	Position  int             `json:"position"`
	Cached    bool            `json:"cached,omitempty"`
	Version   string          `json:"version"`
	Retracted bool            `json:"retracted,omitempty"`
	SHA256    []byte          `json:"sha256,omitempty"`
	Pubspec   json.RawMessage `json:"pubspec"`
	Published time.Time       `json:"published"`
}

// rank is the entry's place in the per-version source rule: a local member's entries first, then a remote member's stored versions, then
// a remote member's other entries, each tier by the members' positions. The engine walks an archive's tiers in the same order, so the
// archive comes from the member whose entry was served.
func (e ventry) rank() (formats.Tier, int) {
	if e.Tier != formats.TierLocal && e.Cached {
		return formats.TierRemoteCached, e.Position
	}
	return e.Tier, e.Position
}

// before reports whether a ranks before b in the resolution order.
func (e ventry) before(b ventry) bool {
	ta, pa := e.rank()
	tb, pb := b.rank()
	return cmp.Or(cmp.Compare(ta, tb), cmp.Compare(pa, pb)) < 0
}

// vholder is a member that holds the package: its discontinuation, and every version it lists, whichever member won it, by which the
// handler tells whether the caller reads the package there.
type vholder struct {
	Member       string   `json:"member"`
	Discontinued bool     `json:"discontinued,omitempty"`
	ReplacedBy   string   `json:"replacedBy,omitempty"`
	Versions     []string `json:"versions"`
	// Copies says that a local member holds the package only as copies of an upstream's versions.
	Copies bool `json:"copies,omitempty"`
}

// vdoc is a local member's part and the merged listing: what the merged-metadata cache keeps. It names no caller, so every caller of one
// plan shares it; the handler leaves out what a caller may not read in the member an entry comes from.
type vdoc struct {
	// Holders are the members that hold the package, in the resolution order.
	Holders []vholder `json:"holders"`
	// Entries are the versions, each once, in pub's order, the oldest first.
	Entries []ventry `json:"entries"`
}

// encode writes the document without the escapes of HTML's characters, so that a pubspec stays as its member serves it.
func (x vdoc) encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(x); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pub: a merged listing does not encode", errs.WithCause(err))
	}
	return b.Bytes(), nil
}

func decodeVirtual(doc []byte) (vdoc, error) {
	var x vdoc
	if err := json.Unmarshal(doc, &x); err != nil {
		return vdoc{}, errs.E(errs.Internal, errs.CodeInternal, "pub: a merged listing does not decode", errs.WithCause(err))
	}
	return x, nil
}

// partOf is a member's part made of its listing: the holder and its entries, those of the versions cached names in the cached tier. A
// listing without a version holds nothing.
func partOf(member string, tier formats.Tier, position int, l Listing, cached map[string]bool) vdoc {
	if len(l.Versions) == 0 {
		return vdoc{}
	}
	h := vholder{Member: member, Discontinued: l.Discontinued, ReplacedBy: l.ReplacedBy, Versions: make([]string, 0, len(l.Versions))}
	entries := make([]ventry, 0, len(l.Versions))
	for _, e := range l.Versions {
		h.Versions = append(h.Versions, e.Version)
		v := ventry{
			Member: member, Tier: tier, Position: position, Cached: cached[e.Version], Version: e.Version, Retracted: e.Retracted,
			Pubspec: e.Pubspec, Published: e.Published,
		}
		if e.SHA256 != ([32]byte{}) {
			v.SHA256 = e.SHA256[:]
		}
		entries = append(entries, v)
	}
	return vdoc{Holders: []vholder{h}, Entries: entries}
}

// Strategy: a package's listing is merged over every member (R-PUB-018). Its advisories and a version's document are made of that
// listing and an archive is the engine's walk of the tiers, so no other path is asked for a document.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if _, ok := listingOf(p); ok {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix is the directory of a package's archives, by which the engine finds the versions a remote member stores.
func (virtualAdapter) ArtifactPrefix(name string) string {
	return "packages/" + name + "/" + segVersions + "/"
}

// errNoListing is the failure of a merge asked for a path that is no listing: the engine asks for none (Strategy).
func errNoListing() error {
	return errs.E(errs.Internal, errs.CodeInternal, "pub: the path is no package's listing")
}

// noAddress leaves a merged entry without its archive_url, which the handler builds on the virtual's address.
func noAddress(string) string { return "" }

// LocalDocument renders a local member's part from its rows (R-ARCH-015): the versions its own listing serves, every one of them,
// whoever asks. The revision is the package row's, 0 for a package the member never held; it is read before the rows, so that a
// commit between the two makes the cached merge a miss.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	name, ok := listingOf(p)
	if !ok {
		return nil, 0, false, errNoListing()
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, 0, false, err
	}
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, name)
	if err != nil {
		return nil, 0, false, err
	}
	rev := revs[member.ID]
	pkg, stored, own, err := storedVersions(ctx, rq.Host, st, member, name)
	if err != nil || len(stored) == 0 {
		return nil, rev, false, err
	}
	all := make(map[string]bool, len(stored))
	for _, r := range stored {
		all[r.Version] = true
	}
	part := partOf(member.Name.String(), formats.TierLocal, 0, rewriteListing(name, nil, pkg, stored, all, noAddress), nil)
	for i := range part.Holders {
		part.Holders[i].Copies = own == 0
	}
	doc, err := part.encode()
	return doc, rev, err == nil, err
}

// Merge takes each version from the first member that has it (R-PUB-018, Q-PUB-25, R-REPO-020): a local member's entry first, then a
// remote member's entry of a version it stores, then a remote member's other entries, each tier by position; two versions are one when
// they are equal in pub's order (1.0.0-01 and 1.0.0-1, R-PUB-003). A remote member's part is its stored upstream listing read as the
// remote reads it, with the versions it holds that the listing no longer names (R-REPO-079), less the versions its delivery rules hold
// back (R-CUR-003) and, for a caller who may not fill it, the versions it does not store (R-AUTHZ-008). A remote member whose listing cannot
// be read is left out with the versions it holds still listed (ADR-325, Q-REPO-500).
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	name, ok := listingOf(p)
	if !ok {
		return formats.MergeResult{}, errNoListing()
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
	all := vdoc{Holders: []vholder{}}
	for _, d := range ordered {
		var part vdoc
		var cause error
		if d.Tier == formats.TierLocal {
			part, err = localPart(d)
		} else {
			part, cause, err = remotePart(ctx, m, rq, st, name, d)
		}
		if err != nil {
			return formats.MergeResult{}, err
		}
		if cause != nil {
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: cause, Held: len(part.Entries) > 0})
		}
		all.Holders, all.Entries = append(all.Holders, part.Holders...), append(all.Entries, part.Entries...)
	}
	all.Entries = firstPerVersion(all.Entries)
	res.Doc, err = all.encode()
	return res, err
}

// localPart reads a local member's part as LocalDocument rendered it, at the member's place in this request's order.
func localPart(d formats.MemberDocument) (vdoc, error) {
	x, err := decodeVirtual(d.Doc)
	for i := range x.Entries {
		x.Entries[i].Position = d.Position
	}
	return x, err
}

// remotePart is a remote member's part (Merge); cause is the failure the member is left out for when its listing cannot be read, and its
// entries are then the versions it holds. What is read of the listing is charged to m.
func remotePart(ctx context.Context, m *workmem.Meter, rq *formats.Request, st Store, name string, d formats.MemberDocument) (part vdoc, cause, err error) {
	up, err := readUpstreamListing(m, d.Doc, name)
	switch {
	case formats.LeavesOut(ctx, d, err):
		up, cause = nil, err
	case err != nil:
		return vdoc{}, nil, err
	}
	pkg, stored, _, err := storedVersions(ctx, rq.Host, st, d.Member, name)
	if err != nil {
		return vdoc{}, nil, err
	}
	cached := make(map[string]bool, len(stored)+len(d.CachedVersions))
	for v, ok := range d.CachedVersions {
		cached[v] = ok
	}
	var versions []string
	for _, r := range stored {
		cached[r.Version] = true
		versions = append(versions, r.Version)
	}
	if up != nil {
		for _, e := range up.entries {
			versions = append(versions, e.version)
		}
	}
	rules := formats.MemberDelivery(rq, d.Member)
	kept := make(map[string]bool, len(versions))
	for _, v := range versions {
		kept[v] = (!d.Restricted || cached[v]) && (rules == nil || rules.Set.Decide(name, v).Delivered)
	}
	return partOf(d.Member.Name.String(), d.Tier, d.Position, rewriteListing(name, up, pkg, stored, kept, noAddress), cached), cause, nil
}

// firstPerVersion keeps, of the entries of the members, each version's entry of the lowest rank, in pub's order, the oldest first; two
// entries of one rank keep the order the members gave them. An entry whose version pub does not read names none.
func firstPerVersion(all []ventry) []ventry {
	best := map[string]ventry{}
	for _, e := range all {
		v, err := pubver.Parse(e.Version)
		if err != nil {
			continue
		}
		if b, ok := best[v.Canonical()]; !ok || e.before(b) {
			best[v.Canonical()] = e
		}
	}
	out := make([]ventry, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b ventry) int { return pubver.CompareStrings(a.Version, b.Version) })
	return out
}

// virtualListingOf is a virtual repository's listing of a package for the caller of rq (R-PUB-018): the package's read decided on the
// virtual, the engine's merge, less the versions the caller may not read in the member each comes from (R-AUTHZ-009) and those the
// endpoint hides, each archive on the virtual's address. The discontinuation is the first member's in which the caller reads a version
// of the package, a local member with copies alone passed over while a later one has it: the package is then the upstream's, and so is
// the mark. A package no member holds, and one of which the caller reads no version, is 404; a partial merge that lists none for
// the caller is 502, since a member that could not be asked may hold it (R-REPO-019 step 7).
func (f *Format) virtualListingOf(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name string) (Listing, error) {
	p := formats.Path{Path: listingPath(name)}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: p.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return Listing{}, err
	}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, f.Classify(p), "")
	if err != nil {
		return Listing{}, err
	}
	x, err := decodeVirtual(m.Bytes)
	if err != nil {
		return Listing{}, err
	}
	l := Listing{Name: name, Partial: m.Partial}
	if rq.Subject.Anonymous {
		plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
		if err != nil {
			return Listing{}, err
		}
		l.Restricted = slices.ContainsFunc(plan.Members, func(m formats.PlannedMember) bool { return m.Tier == formats.TierRemote && !m.MayFill })
	}
	reads := make(map[string]map[string]bool, len(x.Holders))
	copies := true // no member yet but those with copies alone
	for _, h := range x.Holders {
		kept, err := memberReadable(ctx, rq, name, h)
		if err != nil {
			return Listing{}, err
		}
		if len(kept) == 0 {
			continue
		}
		if len(reads) == 0 || copies && !h.Copies {
			l.Discontinued, l.ReplacedBy = h.Discontinued, h.ReplacedBy
		}
		copies = copies && h.Copies
		reads[h.Member] = kept
	}
	links := rq.Host.Links(rq)
	for _, e := range x.Entries {
		if !reads[e.Member][e.Version] {
			continue
		}
		entry := Entry{
			Version: e.Version, Retracted: e.Retracted, ArchiveURL: links.Path(archivePath(name, e.Version)), Pubspec: e.Pubspec,
			Published: e.Published,
		}
		copy(entry.SHA256[:], e.SHA256)
		l.Versions = append(l.Versions, entry)
	}
	switch {
	case len(l.Versions) == 0 && m.Partial:
		return Listing{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"A remote member of this repository could not be asked, and no other member lists a version of "+name+".",
			errs.WithHeader("Cache-Status", m.CacheStatus))
	case len(l.Versions) == 0:
		return Listing{}, notFound("package " + name)
	}
	if m.CacheStatus != "" {
		w.Header().Set("Cache-Status", m.CacheStatus)
	}
	return l, nil
}

// memberReadable are the versions of the package a member holds that the caller may read there (readable on the request made for the
// member: a grant's pattern on it, its delivery rules, the endpoint's view); none of a member the repository no longer has.
func memberReadable(ctx context.Context, rq *formats.Request, name string, h vholder) (map[string]bool, error) {
	mrq, err := memberRequest(rq, h.Member)
	if mrq == nil || err != nil {
		return nil, err
	}
	vs := make([]formats.VersionRow, len(h.Versions))
	for j, v := range h.Versions {
		vs[j].Version = v
	}
	kept, err := readable(ctx, mrq, name, vs)
	if err != nil {
		return nil, err
	}
	return versionSet(kept), nil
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

// versionSet are the versions of rows as written.
func versionSet(vs []formats.VersionRow) map[string]bool {
	out := make(map[string]bool, len(vs))
	for _, v := range vs {
		out[v.Version] = true
	}
	return out
}

// handleVirtualArchive is GET and HEAD of an archive through a virtual repository (R-PUB-018): the engine's walk of the tiers in the
// order the merge takes a version's entry (a local member's item, a remote member's stored archive, a fetch through a remote member), so
// the archive comes from the member whose entry the listing served and its SHA-256 is that entry's. A HEAD is a probe of the member that
// serves it (R-REPO-065).
func (f *Format) handleVirtualArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, v := rq.Params.Get(paramName), rq.Params.Get(paramVersion)
	target := formats.Target{Package: name, Version: v, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := rq.Host.Resolver().Artifact(ctx, rq, rq.Path, f.Classify(rq.Path), immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: v, Files: []formats.Path{rq.Path}})
	}
	return nil
}

// writeTarget is the request the three requests of a publish act on (R-PUB-019, R-REPO-021): the request's own for a local repository, and
// for a virtual repository a request made for its deploy target, decided on the target as a write to it is (Q-ARCH-252). A virtual
// repository without a target answers 405 no_deploy_target, which WriteError words as pub's sentence (Q-PUB-51).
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
