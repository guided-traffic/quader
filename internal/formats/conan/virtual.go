package conan

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// The class virtual (formats/conan.md R-CONAN-021, R-CONAN-022, Q-CONAN-26 to Q-CONAN-28). The virtual engine plans a request (the
// repository's patterns, the pin rules, the claims, the members each caller may read and fill) and keeps the merge of each JSON answer of a
// reference; Conan gives a local member's part from its rows, a remote member's from its stored upstream answer and the revisions it holds,
// and the merge:
//
//	…/revisions of a recipe, …/revisions/<rrev>/search ─▶ Merge: the union, each revision or binary from the first member that holds it,
//	                                                      a remote's stored one before one only its upstream lists (R-REPO-020)
//	…/latest, …/files, a binary's latest, revisions, files ─▶ Merge: the answer of the first member, in (tier, position), that has one
//	…/search of a reference                         ─▶ the virtual's latest, then the binaries of that revision (virtual_read.go)
//	…/files/<file>                                  ─▶ the engine's walk of the tiers; a metadata/ file the first member's (FirstMatch)
//	v2/conans/search?q=                             ─▶ each member searched as itself, each reference once (virtual_read.go)
//	PUT, DELETE                                     ─▶ the deploy target (writeTarget)

// virtualFacts are the descriptor's facts of the class virtual (R-CONAN-001); priority members and claims are the local class's facts.
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// ventry is a revision or a binary of a member's part and of a merged answer, with the member it comes from and its place in the
// resolution order. ID is the revision, or a binary's package ID; Cached says that a remote member stores it, which puts the entry in the
// second tier of a union (R-REPO-019 step 6).
type ventry struct {
	Member   string       `json:"member"`
	Tier     formats.Tier `json:"tier"`
	Position int          `json:"position"`
	Cached   bool         `json:"cached,omitempty"`
	ID       string       `json:"id"`
	Time     time.Time    `json:"time,omitzero"`
	Content  string       `json:"content,omitempty"`
}

// rank is the entry's place in a union: a local member's first, then a remote member's stored one, then a remote member's other ones, each
// tier by the members' positions.
func (e ventry) rank() (formats.Tier, int) {
	if e.Tier != formats.TierLocal && e.Cached {
		return formats.TierRemoteCached, e.Position
	}
	return e.Tier, e.Position
}

func (e ventry) before(b ventry) bool {
	ta, pa := e.rank()
	tb, pb := b.rank()
	return cmp.Or(cmp.Compare(ta, tb), cmp.Compare(pa, pb)) < 0
}

// vdoc is a member's part and the merged answer, which the merged-metadata cache keeps. It names no caller: the plan's members are those
// the caller may read the reference in, and every caller of one plan shares it.
type vdoc struct {
	// Found says that the member holds what the path names, also where it lists nothing: a recipe revision without binaries answers {}.
	Found bool `json:"found"`
	// Entries are the revisions of latest (one) and revisions, newest first, or the binaries of a search by package ID.
	Entries []ventry `json:"entries"`
	// Files are the files of a revision, by path.
	Files []string `json:"files,omitempty"`
}

func (x vdoc) encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(x); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: a merged answer does not encode", errs.WithCause(err))
	}
	return b.Bytes(), nil
}

func decodeVirtual(doc []byte) (vdoc, error) {
	var x vdoc
	if err := json.Unmarshal(doc, &x); err != nil {
		return vdoc{}, errs.E(errs.Internal, errs.CodeInternal, "conan: a merged answer does not decode", errs.WithCause(err))
	}
	return x, nil
}

// union tells the answers merged over every member from those of the first member that has one (R-CONAN-021): the revisions of a recipe,
// where a lockfile's pin is found, and the binaries of a recipe revision.
func (d document) union() bool {
	return d.kind == docRevisions && d.l.isRecipe() || d.kind == docBinaries
}

// merged tells the documents the engine merges: every JSON answer of a reference but the binaries of a reference without its revision,
// which the handler reads through the virtual's latest.
func (d document) merged() bool { return d.json() && (d.kind != docBinaries || d.l.rrev != "") }

// Strategy: every JSON answer of a reference is merged (Merge, whatever the merge takes of each member); a file below metadata/ is the first
// member's (FirstMatch). A file of a revision is the engine's walk of the tiers, which asks no strategy.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if d, ok := documentOf(p); ok && d.merged() {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix is "": the merge reads what a remote member holds of a reference from its revision rows, by revision (heldAnswer), not by
// the versions of the stored paths below a prefix.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

// errNoDocument is the failure of a merge asked for a path that is no merged answer: the handlers ask for none.
func errNoDocument() error {
	return errs.E(errs.Internal, errs.CodeInternal, "conan: the path is no answer a virtual repository merges")
}

// LocalDocument renders a local member's part from its rows (R-ARCH-015): what the member holds of the path, whoever asks; of a file below
// metadata/ its bytes. The document that stands for the package, its recipe search, is no merged answer and holds nothing. The revision is
// the package row's, 0 for a name the member never held; it is read before the rows, so that a commit between the two makes the cached
// merge a miss.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	name := (&Format{}).Classify(p).Package
	if name == "" {
		return nil, 0, false, errNoDocument()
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
	d, ok := documentOf(p)
	switch {
	case !ok || d.json() && !d.merged():
		return nil, rev, false, nil
	case d.kind == docMetadata:
		body, found, err := heldMetadata(ctx, st, d, member.ID)
		return body, rev, found, err
	}
	a, found, err := heldAnswer(ctx, st, d, member.ID)
	if err != nil || !found {
		return nil, rev, false, err
	}
	doc, err := partOf(d, a, member.Name.String(), formats.TierLocal, 0, nil).encode()
	return doc, rev, err == nil, err
}

// heldMetadata is a file below metadata/ of a revision a local member holds.
func heldMetadata(ctx context.Context, st Store, d document, repoID int64) ([]byte, bool, error) {
	row, _, err := st.Revision(ctx, nil, d.l.key(repoID))
	if err != nil || !row.Held {
		return nil, false, err
	}
	body, _, found, err := st.StoredFile(ctx, repoID, d.l.stored(d.l.file), maxDocumentBytes)
	return body, found, err
}

// heldAnswer is what a repository holds of a document, read from its rows as a local answers it (answers.go): found is false where it holds
// nothing the path names. A binary is held with its recipe revision only.
func heldAnswer(ctx context.Context, st Store, d document, repoID int64) (docAnswer, bool, error) {
	k := d.l.key(repoID)
	if !d.l.isRecipe() || d.kind == docBinaries {
		if row, _, err := st.Revision(ctx, nil, k.Recipe()); err != nil || !row.Held {
			return docAnswer{}, false, err
		}
	}
	switch d.kind {
	case docLatest, docRevisions:
		limit := maxAnswerEntries
		if d.kind == docLatest {
			limit = 1
		}
		ds, err := st.Revisions(ctx, nil, k, limit)
		return docAnswer{revisions: ds}, len(ds) > 0, err
	case docFiles:
		row, _, err := st.Revision(ctx, nil, k)
		if err != nil || !row.Held {
			return docAnswer{}, false, err
		}
		files, err := st.Files(ctx, nil, row.ID)
		a := docAnswer{files: make([]string, len(files))}
		for i, f := range files {
			a.files[i] = f.Path
		}
		return a, true, err
	case docBinaries:
		bs, err := st.Binaries(ctx, k, maxBinaryBytes)
		if err == nil && size(bs) > maxBinaryBytes {
			err = binariesTooLarge(d.l.rrev)
		}
		return docAnswer{binaries: bs}, true, err
	}
	return docAnswer{}, false, errNoDocument()
}

// partOf is a member's part of a document made of what it answers: its revisions or binaries as entries, those cached names in the cached
// tier, and its files.
func partOf(d document, a docAnswer, member string, tier formats.Tier, position int, cached map[string]bool) vdoc {
	x := vdoc{Found: true, Entries: []ventry{}}
	entry := func(id string) ventry {
		return ventry{Member: member, Tier: tier, Position: position, Cached: cached[id], ID: id}
	}
	switch d.kind {
	case docLatest, docRevisions:
		for _, r := range a.revisions {
			e := entry(r.Revision)
			e.Time = r.RevisedAt
			x.Entries = append(x.Entries, e)
		}
	case docBinaries:
		for _, b := range a.binaries {
			e := entry(b.PackageID)
			e.Content = string(b.Conaninfo)
			x.Entries = append(x.Entries, e)
		}
	case docFiles:
		x.Files = slices.Clone(a.files)
	}
	return x
}

// Merge merges a JSON answer of a reference over the members (R-CONAN-021, Q-CONAN-26, Q-CONAN-27, R-REPO-020): the revisions of a recipe
// and the binaries of a recipe revision as a union, each entry from the first member that holds it, a local member's first, then a remote
// member's stored one, then a remote member's other ones, each tier by position; every other answer from the first member, in (tier,
// position), that has one. A remote member's part is its stored upstream answer read as the remote reads it, with what it holds beside it,
// and for a caller who may not fill it only what it holds (R-AUTHZ-008). A remote member whose answer cannot be read is left out with what
// it holds still listed (ADR-325, Q-REPO-500).
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	d, ok := documentOf(p)
	if !ok || !d.merged() {
		return formats.MergeResult{}, errNoDocument()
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
	parts := make([]vdoc, 0, len(ordered))
	for _, m := range ordered {
		var part vdoc
		var cause error
		if m.Tier == formats.TierLocal {
			part, err = localPart(m)
		} else {
			var gone bool
			if gone, err = goneUpstream(ctx, rq, m, p); err == nil {
				part, cause, err = remotePart(ctx, st, d, m, gone)
			}
		}
		if err != nil {
			return formats.MergeResult{}, err
		}
		if cause != nil {
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: m.Member, Cause: cause, Held: part.Found})
		}
		parts = append(parts, part)
	}
	merged := firstOf(parts)
	if d.union() {
		merged = unionOf(d, parts)
	}
	res.Doc, err = merged.encode()
	return res, err
}

// localPart reads a local member's part as LocalDocument rendered it, at the member's place in this request's order.
func localPart(m formats.MemberDocument) (vdoc, error) {
	x, err := decodeVirtual(m.Doc)
	for i := range x.Entries {
		x.Entries[i].Member, x.Entries[i].Position = m.Member.Name.String(), m.Position
	}
	return x, err
}

// remotePart is a remote member's part (Merge): its upstream's answer with what it holds beside it, as handleDocument answers on the remote
// itself, and for a caller who may not fill it what it holds alone. cause is the failure the member is left out for when the answer cannot
// be read; its part is then what it holds.
func remotePart(ctx context.Context, st Store, d document, m formats.MemberDocument, gone bool) (part vdoc, cause, err error) {
	up, err := readAnswer(d, m.Doc)
	switch {
	case formats.LeavesOut(ctx, m, err):
		cause = err
	case err != nil:
		return vdoc{}, nil, err
	}
	held, found, err := heldAnswer(ctx, st, d, m.Member.ID)
	if err != nil {
		return vdoc{}, nil, err
	}
	cached := make(map[string]bool, len(m.CachedVersions))
	for id, ok := range m.CachedVersions {
		cached[id] = ok
	}
	for _, r := range held.revisions {
		cached[r.Revision] = true
	}
	for _, b := range held.binaries {
		cached[b.PackageID] = true
	}
	offered := cause == nil
	if gone && found {
		up, offered = docAnswer{}, false
	}
	if m.Restricted {
		up = keepCached(up, cached)
		offered = offered && (len(up.revisions) > 0 || len(up.binaries) > 0)
	}
	a, found := joinHeld(d, up, held, offered, found)
	if !found {
		return vdoc{}, cause, nil
	}
	return partOf(d, a, m.Member.Name.String(), m.Tier, m.Position, cached), cause, nil
}

// goneUpstream says whether the upstream answered 404 for a remote member's stored document after the member stored it (R-REPO-079). The
// stored answer then stands only where the member holds nothing of the reference, as on the remote itself (documents.go, Q-CONAN-51).
func goneUpstream(ctx context.Context, rq *formats.Request, m formats.MemberDocument, p formats.Path) (bool, error) {
	if m.Doc == nil {
		return false, nil
	}
	mrq, err := memberRequest(rq, m.Member.Name)
	if mrq == nil || err != nil {
		return false, err
	}
	s, err := rq.Host.Remote().EntryState(ctx, mrq, p)
	return !s.GoneAt.IsZero(), err
}

// keepCached is an upstream's answer to a caller who may not fill the remote: the revisions and binaries it stores, and no file list, which
// names files it may not hold.
func keepCached(up docAnswer, cached map[string]bool) docAnswer {
	return docAnswer{
		revisions: slices.DeleteFunc(slices.Clone(up.revisions), func(r rows.Dated) bool { return !cached[r.Revision] }),
		binaries:  slices.DeleteFunc(slices.Clone(up.binaries), func(b rows.Binary) bool { return !cached[b.PackageID] }),
	}
}

// joinHeld is a remote member's answer: the upstream's where it offers one, with what the remote holds and the upstream does not name
// (R-REPO-079, Q-REPO-494); latest and files are the upstream's as long as it has them, as on the remote itself (documents.go).
func joinHeld(d document, up, held docAnswer, offered, found bool) (docAnswer, bool) {
	switch d.kind {
	case docRevisions:
		a := docAnswer{revisions: joinRevisions(up.revisions, held.revisions)}
		return a, len(a.revisions) > 0
	case docBinaries:
		return docAnswer{binaries: joinBinaries(up.binaries, held.binaries)}, offered || found
	case docLatest:
		if offered && len(up.revisions) > 0 {
			return up, true
		}
	case docFiles:
		if offered && up.files != nil {
			return up, true
		}
	}
	return held, found
}

// firstOf is the answer of the first part, in the order of the parts, that has one.
func firstOf(parts []vdoc) vdoc {
	for _, x := range parts {
		if x.Found {
			return x
		}
	}
	return vdoc{Entries: []ventry{}}
}

// unionOf keeps, of the entries of the parts, each revision's or binary's of the lowest rank: revisions newest first and of two with one time
// the one whose text is later, binaries by package ID. Two entries of one rank keep the order of the parts.
func unionOf(d document, parts []vdoc) vdoc {
	best := map[string]ventry{}
	out := vdoc{Entries: []ventry{}}
	for _, x := range parts {
		out.Found = out.Found || x.Found
		for _, e := range x.Entries {
			if b, ok := best[e.ID]; !ok || e.before(b) {
				best[e.ID] = e
			}
		}
	}
	for _, e := range best {
		out.Entries = append(out.Entries, e)
	}
	slices.SortFunc(out.Entries, func(a, b ventry) int {
		if d.kind == docBinaries {
			return cmp.Compare(a.ID, b.ID)
		}
		return cmp.Or(b.Time.Compare(a.Time), cmp.Compare(b.ID, a.ID))
	})
	return out
}

// answer is the merged answer as a remote's docAnswer, which the renderers of every class write.
func (x vdoc) answer(d document) docAnswer {
	var a docAnswer
	switch d.kind {
	case docLatest, docRevisions:
		for _, e := range x.Entries {
			a.revisions = append(a.revisions, rows.Dated{Revision: e.ID, RevisedAt: e.Time})
		}
	case docBinaries:
		for _, e := range x.Entries {
			a.binaries = append(a.binaries, rows.Binary{PackageID: e.ID, Conaninfo: []byte(e.Content)})
		}
	case docFiles:
		a.files = x.Files
	}
	return a
}

// writeTarget is the request a write acts on (R-CONAN-022, R-REPO-021): the request's own for a local repository, and for a virtual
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
