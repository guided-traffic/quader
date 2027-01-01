package nuget

import (
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/merge"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The v2 feed of a virtual repository (R-NUGET-047). A query that reads one ID is answered from the merge of the ID's registration
// entries R-NUGET-017 builds for the v3 routes, through the virtual engine's merged-metadata cache: namespace claims and priority
// members first, then the member tier resolution picks wins each version, each entry naming the member it came from. A version is
// written from that entry, completed with what its member stores of it (the .nuspec's properties once its package is cached, the
// download count, the SHA-512 and the size); one a remote member has not cached carries the SHA-512 its v2 upstream announced. The
// latest flags are over the merged versions the request may see; the entry's addresses are the virtual repository's, and its download
// is answered by the member that holds the version (R-NUGET-044). A search goes to search_v2.go; a push and a delete are sent to the
// deployment target by the dispatcher, as a v3 push is (R-NUGET-019).
//
//	query ──► ID? ──► Authorize, exposure ──► Resolver.Metadata (registration entries) ──► stored facts per member ──► answerCandidates
//	      └─► search ──► v2VirtualSearch

// v2Virtual answers a query of a virtual repository's v2 feed.
func (f *Format) v2Virtual(ctx context.Context, rq *formats.Request, q odata.Query) (v2Answer, error) {
	lowerID, named := v2NamedID(rq, q)
	if !named {
		return f.v2VirtualSearch(ctx, rq, q)
	}
	if lowerID == "" {
		return v2Answer{}, nil
	}
	key := ""
	if q.Function == odata.PackageByKey {
		key = rq.Params.Get("version")
	}
	cands, err := f.v2VirtualVersions(ctx, rq, lowerID)
	if err != nil {
		return v2Answer{}, err
	}
	return answerCandidates(ctx, rq, q, key, lowerID, cands)
}

// v2VirtualVersions are the merged versions of lowerID the request may see through the virtual repository. The read is decided on the
// ID's registration entries as the v3 routes decide it, so an ID the caller may not read is an ID without versions (Q-NUGET-222); an ID
// no member holds is one too. A merge that left out a member that could not be asked is answered, as the v3 documents answer it.
func (f *Format) v2VirtualVersions(ctx context.Context, rq *formats.Request, lowerID string) ([]v2Candidate, error) {
	p := formats.Path{Path: registrationDocumentPath(lowerID)}
	err := rq.Host.Authorize(ctx, rq, formats.Target{Package: lowerID, Path: p.Path, Actions: []formats.Action{formats.ActionRead}})
	if errs.KindOf(err) == errs.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	view := viewOf(rq)
	if view != nil && !view.Package(lowerID) {
		return nil, nil
	}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, p, f.Classify(p), VariantRegistration)
	if errs.KindOf(err) == errs.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if m.Partial {
		f.replicaOf(rq.Host).virt.skipped(rq.Repo.Name.String(), reasonUnavailable)
	}
	entries, err := merge.Decode(m.Bytes)
	if err != nil {
		return nil, err
	}
	keep := exposes(view, lowerID)
	stored, err := f.memberFacts(ctx, rq, lowerID, entries)
	if err != nil {
		return nil, err
	}
	cands := make([]v2Candidate, 0, len(entries))
	for _, e := range entries {
		if keep != nil && !keep(e.Version) {
			continue
		}
		reg, _ := versionOf(e)
		cands = append(cands, v2Candidate{reg: reg, sha512: e.SHA512}.withStored(stored[e.Source][e.Version]))
	}
	return cands, nil
}

// memberFacts reads what each member an entry came from stores of the ID's versions, by the member's key and the version's URL form:
// two reads of the member's rows per member that supplied an entry.
func (f *Format) memberFacts(ctx context.Context, rq *formats.Request, lowerID string, entries []merge.Entry) (map[string]map[string]*rows.V2Entry, error) {
	ids := map[string]int64{}
	for _, m := range rq.Repo.Members() {
		if n, err := strconv.ParseInt(m.ID, 10, 64); err == nil {
			ids[m.Name.String()] = n
		}
	}
	out := map[string]map[string]*rows.V2Entry{}
	for _, e := range entries {
		if _, read := out[e.Source]; read {
			continue
		}
		id, ok := ids[e.Source]
		if !ok {
			out[e.Source] = nil // a member the plan reached through a nested virtual repository is not on the list: its entry as merged
			continue
		}
		facts, err := storedV2(ctx, rq.Host, id, lowerID)
		if err != nil {
			return nil, err
		}
		out[e.Source] = facts
	}
	return out, nil
}
