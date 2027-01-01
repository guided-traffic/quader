package composer

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The virtual class (formats/composer.md R-COMPOSER-019, R-COMPOSER-020, R-COMPOSER-022, Q-COMPOSER-24). The virtual engine plans a
// request (the repository's patterns, the pin rules, the claims, the members each caller may read and fill) and caches the merge of one
// package's document; Composer gives a local member's entries from its rows, a remote member's from its stored upstream document, and the
// merge by normalized version.
//
//	GET p2/<name>.json ──▶ the engine: plan (claims first) ──▶ local members: LocalDocument (the rows, the entry each renders)
//	                                                     └─▶ remote members: the stored upstream document (+ held versions, rules, fill right)
//	                    Merge: each version from the first member in (tier, position), a remote's stored version in the cached tier
//	                    the handler: the entries each member lets the caller read, each dist on the virtual, minified ──▶ the document
//	GET <name>/<v>.zip, dist/<name>/<v>/<token>.<t> ──▶ the engine's walk of the tiers in the same order: the member whose entry
//	                    was served (a remote's archive only where the virtual's document names it: virtualEntry)
//	PUT <name>/<v>.zip ──▶ the deploy target (writeTarget, R-COMPOSER-020)
//	POST api/security-advisories ──▶ the virtual's own answer (advisories.go, R-COMPOSER-021)

// virtualFacts are the descriptor's facts of the class virtual (R-COMPOSER-019); priority members and claims are the local class's facts.
func virtualFacts(d *formats.Descriptor) {
	d.Classes = append(d.Classes, formats.Virtual)
}

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{f: f} }

type virtualAdapter struct{ f *Format }

var _ formats.VirtualAdapter = virtualAdapter{}

// ventry is one entry of a member's part and of a merged document: the entry as its member serves it with the dist's url relative to the
// repository (the virtual's address is the request's, joined at the answer), the version as written and normalized, the archive's path
// in the member and in the virtual, and the member it comes from with its place in the resolution order. Cached says that a remote member
// stores the version, which puts the entry in the second tier (R-REPO-019 step 6).
type ventry struct {
	Member     string          `json:"member"`
	Tier       formats.Tier    `json:"tier"`
	Position   int             `json:"position"`
	Cached     bool            `json:"cached,omitempty"`
	Version    string          `json:"version"`
	Normalized string          `json:"normalized"`
	Path       string          `json:"path"`
	Entry      json.RawMessage `json:"entry"`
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

// vfilter is a remote member's filter member of the document as its upstream wrote it (R-COMPOSER-022).
type vfilter struct {
	Member string          `json:"member"`
	Filter json.RawMessage `json:"filter"`
}

// vdoc is a local member's part and the merged document: what the merged-metadata cache keeps. It names no caller, so every caller of one
// plan shares it; the handler leaves out what a caller may not read in the member an entry comes from.
type vdoc struct {
	Entries []ventry  `json:"entries"`
	Filters []vfilter `json:"filters,omitempty"`
}

func (x vdoc) encode() ([]byte, error) {
	if x.Entries == nil {
		x.Entries = []ventry{}
	}
	b, err := json.Marshal(x)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return b, nil
}

func decodeVirtual(doc []byte) (vdoc, error) {
	var x vdoc
	if err := json.Unmarshal(doc, &x); err != nil {
		return vdoc{}, errs.E(errs.Internal, errs.CodeInternal, "A merged document of the Composer format does not decode.", errs.WithCause(err))
	}
	return x, nil
}

// Strategy: a package's documents are merged over every member (R-COMPOSER-019). packages.json is the virtual's own, an archive the
// engine's walk of the tiers, so no other path is asked for a document.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if _, _, ok := documentOf(p); ok {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix is "": a remote's archive is named by a token, not by its version, so the merge reads a remote member's stored versions
// from its version rows instead (memberPart).
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

// LocalDocument renders a local member's part from its rows (R-ARCH-015): the entries of the stability the path asks, as the member's own
// document renders them (entryOf) with the dist's url relative to the repository. A member holds the package when it holds a live version
// of either stability, so that the dev versions' document of a package with tagged versions only is an empty list, as a local's is. The
// revision is the package row's, 0 for a package the member never held. The entries, as they are before minifying, have the bound of a
// rendered document; one past it refuses the merge, for without the member another's entry would stand for its version. Each is charged
// with its copy in the encoded part before it is written.
func (a virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	name, dev, ok := documentOf(p)
	if !ok {
		return nil, 0, false, errs.E(errs.Internal, errs.CodeInternal, "The path is no package document of the Composer format.")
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
	abandoned, err := abandonedMember(ctx, st, member.ID, name)
	if err != nil {
		return nil, 0, false, err
	}
	lim := a.f.limits()
	key := member.Name.String()
	held := false
	var x vdoc
	mem := newRowsMeter(ctx)
	defer mem.Release()
	text := a.f.text(func(n int64) error { return mem.Add(entryCost + partCopies*n) })
	text.tooLarge = ownTooLarge(name + " in the member " + key)
	if err := mem.before(); err != nil {
		return nil, 0, false, err
	}
	begin := func() { held, x, text.size = false, vdoc{}, 0; mem.restart() }
	err = st.Entries(ctx, member.ID, name, begin, func(v *rows.Version) error {
		held = true
		if (semver.ParseStability(v.Version) == semver.Dev) != dev {
			return nil
		}
		e, err := entryOf(v, "", abandoned, lim)
		if err != nil {
			return err
		}
		if err := text.take(e.Size()); err != nil {
			return err
		}
		x.Entries = append(x.Entries, ventry{
			Member: key, Tier: formats.TierLocal, Version: v.Version, Normalized: v.Normalized, Path: archivePath(name, v.Version),
			Entry: e.AppendJSON(nil),
		})
		return nil
	})
	if err != nil || !held {
		return nil, rev, false, err
	}
	doc, err := x.encode()
	return doc, rev, err == nil, err
}

// Merge takes each version from the first member that has it (R-COMPOSER-019, Q-COMPOSER-24, R-REPO-020): a local member's entry first,
// then a remote member's entry of a version it stores, then a remote member's other entries, each tier by position; two versions are one
// when they normalize alike (1.2.0 and v1.2.0, R-COMPOSER-004). The entries are listed newest first. A remote member's part is its stored
// upstream document read as the remote reads it (an entry it cannot serve left out), with the versions it stored that the document no
// longer lists (R-REPO-079), less the versions its delivery rules hold back (R-CUR-003) and, for a caller who may not fill it, the versions
// it does not store (R-AUTHZ-008); its filter member is kept beside (R-COMPOSER-022). A remote member whose document cannot be read is
// left out with the versions it stores still listed (ADR-325, Q-REPO-500).
func (a virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	name, dev, ok := documentOf(p)
	if !ok {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The path is no merged document of the Composer format.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return formats.MergeResult{}, err
	}
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(x, y formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(x.Tier, y.Tier), cmp.Compare(x.Position, y.Position))
	})
	// Each expanded entry becomes text of its own here, which the parts share no more: it is charged until the merge is written.
	texts := newMeter(ctx)
	defer texts.Release()
	var res formats.MergeResult
	var all []ventry
	var filters []vfilter
	for _, d := range ordered {
		part, err := a.memberPart(ctx, texts, rq, st, name, dev, d)
		if err != nil {
			return formats.MergeResult{}, err
		}
		if part.cause != nil {
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: part.cause, Held: len(part.entries) > 0})
		}
		all = append(all, part.entries...)
		if part.filter != nil {
			filters = append(filters, vfilter{Member: d.Member.Name.String(), Filter: part.filter})
		}
	}
	doc, err := vdoc{Entries: firstPerVersion(all), Filters: filters}.encode()
	if err != nil {
		return formats.MergeResult{}, err
	}
	res.Doc = doc
	return res, nil
}

// part is one member's entries as the merge takes them, with a remote member's filter; cause is the failure a remote member whose document
// cannot be read is left out for, and its entries are then the versions it stores.
type part struct {
	entries []ventry
	filter  json.RawMessage
	cause   error
}

// partCopies is what a local member's part holds of the text of its entries: the entry's own and the encoded part.
const partCopies = 2

// mergeCopies is what a merge holds of the text of its entries: the entry's own, the encoder's buffer and the merged document.
const mergeCopies = 3

// memberPart reads one member's part, whose entries' text it charges to texts.
func (a virtualAdapter) memberPart(ctx context.Context, texts *workmem.Meter, rq *formats.Request, st Store, name string, dev bool, d formats.MemberDocument) (part, error) {
	key := d.Member.Name.String()
	if d.Tier == formats.TierLocal {
		if err := texts.Add(mergeCopies * int64(len(d.Doc))); err != nil {
			return part{}, err
		}
		x, err := decodeVirtual(d.Doc)
		if err != nil {
			return part{}, err
		}
		for i := range x.Entries {
			x.Entries[i].Member, x.Entries[i].Tier, x.Entries[i].Position = key, formats.TierLocal, d.Position
		}
		return part{entries: x.Entries}, nil
	}
	lim := a.f.limits()
	mem := newMeter(ctx)
	defer mem.Release()
	up, err := readDocument(ctx, mem, d.Doc, name, dev, lim)
	var cause error
	switch {
	case formats.LeavesOut(ctx, d, err):
		cause, up = err, &upstreamDocument{}
	case err != nil:
		return part{}, err
	}
	entries, stored, sums, err := withHeld(ctx, mem, st, d.Member.ID, name, dev, up.entries, lim)
	if err != nil {
		return part{}, err
	}
	// What a remote member stores is its rows' versions; the engine's cached versions are the kit's and any listing's besides.
	for v := range d.CachedVersions {
		stored[normalizedOf(v)] = true
	}
	rules := formats.MemberDelivery(rq, d.Member)
	out := make([]ventry, 0, len(entries))
	var text []byte
	for _, r := range entries {
		switch {
		case rules != nil && !rules.Set.Decide(name, r.version).Delivered:
			continue
		case d.Restricted && !stored[r.normalized]:
			continue
		}
		text = rewriteEntry(r, "", sums[r.path()]).AppendJSON(text[:0])
		if err := texts.Add(entryCost + mergeCopies*int64(len(text))); err != nil {
			return part{}, err
		}
		out = append(out, ventry{
			Member: key, Tier: d.Tier, Position: d.Position, Cached: stored[r.normalized], Version: r.version, Normalized: r.normalized,
			Path: r.path(), Entry: bytes.Clone(text),
		})
	}
	return part{entries: out, filter: up.filter, cause: cause}, nil
}

// withHeld are a remote's entries of a stability with the versions it stored that they do not list appended (R-REPO-079), as the remote's
// own document lists them (renderWithHeld); stored names the normalized versions it stores, sums the stored archive's SHA-1 by its
// address. What the appended entries hold is charged to mem after the walk: a wait for memory within it would hold a database connection.
func withHeld(ctx context.Context, mem *workmem.Meter, st Store, repoID int64, name string, dev bool, listedEntries []remoteEntry, lim untrusted.Limits,
) ([]remoteEntry, map[string]bool, map[string]string, error) {
	var (
		listed, stored map[string]bool
		sums           map[string]string
		entries        []remoteEntry
		held           int64
	)
	begin := func() {
		listed = make(map[string]bool, len(listedEntries))
		for _, e := range listedEntries {
			listed[e.normalized] = true
		}
		stored, sums = map[string]bool{}, map[string]string{}
		entries, held = slices.Clip(listedEntries), 0
	}
	err := st.Entries(ctx, repoID, name, begin, func(v *rows.Version) error {
		r, ok := heldEntry(v, dev, lim)
		if !ok {
			return nil
		}
		stored[r.normalized], sums[r.path()] = true, hex.EncodeToString(v.SHA1[:])
		if !listed[r.normalized] {
			listed[r.normalized] = true
			entries, held = append(entries, r), held+entryCost+int64(len(r.entry))*memberCost+int64(len(v.Entry))
		}
		return nil
	})
	if err == nil {
		err = mem.Add(held)
	}
	return entries, stored, sums, err
}

// firstPerVersion keeps, of the entries of the members, each normalized version's entry of the lowest rank, newest first by R-COMPOSER-004's
// order; two entries of one rank keep the order the members gave them.
func firstPerVersion(all []ventry) []ventry {
	best := map[string]int{}
	for i, e := range all {
		j, ok := best[e.Normalized]
		if !ok || e.before(all[j]) {
			best[e.Normalized] = i
		}
	}
	out := make([]ventry, 0, len(best))
	for i, e := range all {
		if best[e.Normalized] == i {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(x, y ventry) int { return bytes.Compare(semver.Key(y.Version), semver.Key(x.Version)) })
	return out
}

// handleVirtualMetadata is GET and HEAD of a virtual's `p2/<name>.json` and `p2/<name>~dev.json` (R-COMPOSER-019): the engine's merge, less
// the entries the caller may not read in the member each comes from (R-AUTHZ-009) and the versions the endpoint hides, each dist on the
// virtual's address, minified, with the filter entries of the members whose entries it serves (R-COMPOSER-022). A package no member holds,
// and one of which the caller reads nothing, is 404. The rendering is kept in the rendition cache by the merged bytes and the part the
// caller reads; its date is the document's (writeDoc).
func (f *Format) handleVirtualMetadata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, dev := rq.Params.Get(paramName), rq.Params.Get(paramDev) == "1"
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	mem := newMeter(ctx)
	defer mem.Release()
	x, status, merged, err := f.virtualDocument(ctx, mem, rq, rq.Path)
	if err != nil {
		return err
	}
	keep, err := virtualReadable(ctx, rq, name, x.Entries)
	if err != nil {
		return err
	}
	var kept []string
	for i, e := range x.Entries {
		if keep[i] {
			kept = append(kept, e.Path)
		}
	}
	if status != "" {
		w.Header().Set("Cache-Status", status)
	}
	if len(kept) == 0 {
		return notFound("package " + name)
	}
	variant := "virtual-tagged"
	if dev {
		variant = "virtual-dev"
	}
	if len(kept) < len(x.Entries) {
		// The caller reads a part of the entries: the document of that part is its own.
		variant += "@" + digestOf(kept)
	}
	base := rq.Host.Links(rq).Repository()
	sum := sha256.Sum256(merged)
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Package: name, Variant: variant + "@" + hex.EncodeToString(sum[:]), Encoding: encodingIdentity, BaseURL: base,
		Endpoint: rq.Endpoint.Name, Exposure: formats.DocumentFingerprint(rq), Settings: strconv.FormatInt(rq.Repo.Serving, 10),
		RenderVersion: renderVersion,
	}
	body, err := rq.Host.Renditions().Load(ctx, key, func(context.Context) ([]byte, error) {
		return renderVirtual(f.text(mem.Add), name, x, keep, base, f.limits())
	})
	if err != nil {
		return err
	}
	gz := key
	gz.Encoding = encodingGzip
	return f.writeDoc(ctx, w, rq, body, base, &gz)
}

// virtualDocument is the engine's merge of a package's document p, decoded, with its Cache-Status and its bytes. The decoded entries are
// text of the request's own, charged to mem.
func (f *Format) virtualDocument(ctx context.Context, mem *workmem.Meter, rq *formats.Request, p formats.Path) (vdoc, string, []byte, error) {
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, f.Classify(p), "")
	if err != nil {
		return vdoc{}, "", nil, err
	}
	if err := mem.Add(int64(len(m.Bytes))); err != nil {
		return vdoc{}, "", nil, err
	}
	x, err := decodeVirtual(m.Bytes)
	return x, m.CacheStatus, m.Bytes, err
}

// renderVirtual writes the document a client reads of a merge (R-COMPOSER-019): {"minified": "composer/2.0", "packages": {"<name>":
// [ … ]}}, the entries keep names, each with its dist's url on the virtual's address base and minified against the one before, and the
// union of the filter members of the members whose entries it lists (unionFilters). The document is written to text.
func renderVirtual(text *documentText, name string, x vdoc, keep []bool, base string, lim untrusted.Limits) ([]byte, error) {
	text.tooLarge = ownTooLarge(name)
	text.open(name)
	served := map[string]bool{}
	for i, ve := range x.Entries {
		if !keep[i] {
			continue
		}
		e, err := minify.ParseEntry(ve.Entry, lim)
		if err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "A merged entry of "+name+" does not read.", errs.WithCause(err))
		}
		if e, err = onRepository(e, base); err != nil {
			return nil, err
		}
		served[ve.Member] = true
		if err := text.add(e); err != nil {
			return nil, err
		}
	}
	return text.end(unionFilters(x.Filters, served))
}

// distRef is a dist as the merge keeps it: a local's and a remote's alike (dist, remoteDist), the url relative to the repository.
type distRef struct {
	Type      string          `json:"type"`
	URL       string          `json:"url"`
	Reference json.RawMessage `json:"reference,omitempty"`
	Shasum    string          `json:"shasum"`
}

// onRepository is an entry with its dist's url on the repository's address base.
func onRepository(e minify.Entry, base string) (minify.Entry, error) {
	out := slices.Clone(e)
	for i, m := range out {
		if m.Key != memberDist {
			continue
		}
		var d distRef
		if err := json.Unmarshal(m.Value, &d); err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "A merged entry's dist does not read.", errs.WithCause(err))
		}
		d.URL = base + d.URL
		b, err := json.Marshal(d)
		if err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
		}
		out[i].Value = b
	}
	return out, nil
}

// unionFilters is the filter member of a merged document (R-COMPOSER-022): of the members in served, each list's entries in the members'
// order, an entry once; a list whose value is no array is the first such member's. nil for none.
func unionFilters(fs []vfilter, served map[string]bool) json.RawMessage {
	lists := map[string][]json.RawMessage{}
	seen := map[string]bool{}
	var other map[string]json.RawMessage
	for _, f := range fs {
		if !served[f.Member] {
			continue
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(f.Filter, &m) != nil {
			continue
		}
		for list, raw := range m {
			var items []json.RawMessage
			if json.Unmarshal(raw, &items) != nil {
				if other == nil {
					other = map[string]json.RawMessage{}
				}
				if _, ok := other[list]; !ok {
					other[list] = raw
				}
				continue
			}
			for _, it := range items {
				if k := list + "\x00" + string(compactJSON(it)); !seen[k] {
					seen[k] = true
					lists[list] = append(lists[list], compactJSON(it))
				}
			}
		}
	}
	out := map[string]json.RawMessage{}
	for list, raw := range other {
		if _, ok := lists[list]; !ok {
			out[list] = raw
		}
	}
	for list, items := range lists {
		b, err := json.Marshal(items)
		if err != nil {
			continue
		}
		out[list] = b
	}
	if len(out) == 0 {
		return nil
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return b
}

// virtualReadable reports, for each merged entry, whether the caller may read it in the member it comes from (R-AUTHZ-005, R-AUTHZ-009):
// a grant's pattern on a member decides that member's entries, whatever another member allows, and the endpoint's view hides a version
// (R-EP-018). An entry of a member the repository no longer has is left out.
func virtualReadable(ctx context.Context, rq *formats.Request, name string, entries []ventry) ([]bool, error) {
	byMember := map[string][]int{}
	var order []string
	for i, e := range entries {
		if _, ok := byMember[e.Member]; !ok {
			order = append(order, e.Member)
		}
		byMember[e.Member] = append(byMember[e.Member], i)
	}
	keep := make([]bool, len(entries))
	for _, key := range order {
		mrq, ok, err := memberRequest(rq, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		kept, err := keepReadable(ctx, mrq, name, byMember[key], false, func(i int) (string, string) { return entries[i].Version, entries[i].Path })
		if err != nil {
			return nil, err
		}
		for _, i := range kept {
			keep[i] = true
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

// handleVirtualArchive answers a local version's archive through a virtual repository (R-COMPOSER-019): the engine's walk of the tiers,
// a local member's item first in the members' order, the order the merge takes a version's entry in, so the archive comes from the member
// whose entry the document served and its bytes are that entry's shasum.
func (f *Format) handleVirtualArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	return rq.Host.Resolver().Artifact(ctx, rq, rq.Path, f.Classify(rq.Path), immutableWriter{w})
}

// handleVirtualDist answers a remote version's archive through a virtual repository (R-COMPOSER-019, Q-COMPOSER-48): only an archive the
// virtual's document names for the caller, so that the member's delivery rules and the caller's reads decide it before an upstream is
// asked, as a remote's own answer reads the version first (handleRemoteDist); then the engine's walk of the tiers, a remote member's stored
// archive before a fetch, which serves it from the member whose entry was served. A HEAD is a probe of that member (R-REPO-065).
func (f *Format) handleVirtualDist(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, dev := rq.Params.Get(paramName), rq.Params.Get(paramDev) == "1"
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	e, err := f.virtualEntry(ctx, rq, name, dev, rq.Path.Path)
	if err != nil {
		return err
	}
	if err := rq.Host.Resolver().Artifact(ctx, rq, rq.Path, f.Classify(rq.Path), immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: semver.Display(e.Normalized), Files: []formats.Path{rq.Path}})
	}
	return nil
}

// virtualEntry is the entry of the virtual's document of name and stability that names the archive at path and that the caller reads; an
// archive the document does not name for the caller is 404.
func (f *Format) virtualEntry(ctx context.Context, rq *formats.Request, name string, dev bool, path string) (ventry, error) {
	mem := newMeter(ctx)
	defer mem.Release()
	x, _, _, err := f.virtualDocument(ctx, mem, rq, formats.Path{Path: documentPath(name, dev)})
	switch {
	case err == nil:
	case errs.KindOf(err) == errs.NotFound:
		return ventry{}, notFound("archive " + path)
	default:
		return ventry{}, err
	}
	i := slices.IndexFunc(x.Entries, func(e ventry) bool { return e.Path == path })
	if i < 0 {
		return ventry{}, notFound("archive " + path)
	}
	keep, err := virtualReadable(ctx, rq, name, x.Entries[i:i+1])
	if err != nil {
		return ventry{}, err
	}
	if !keep[0] {
		return ventry{}, notFound("archive " + path)
	}
	return x.Entries[i], nil
}

// writeTarget is the request an upload acts on (R-COMPOSER-020, R-REPO-021): the request's own for a local repository, and for a virtual
// repository a request made for its deploy target, decided on the target as a write to it is (Q-ARCH-252). A virtual repository without a
// target answers 405 no_deploy_target.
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
