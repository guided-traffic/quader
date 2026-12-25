package conan

import (
	"cmp"
	"context"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
)

// The reads of a virtual repository (R-CONAN-021, R-CONAN-024): the merged answers of virtual.go, rendered as every class answers them, a
// file from the member that holds it, and the recipe search over the members.

// mergedAnswer reads the merged answer at the document seg of the reading's location: the engine's merge (Resolver.Metadata) with its
// Cache-Status on w. A reference no member holds is 404; a partial merge that holds nothing is 502, since a member that could not be asked
// may hold it (R-REPO-019 step 7).
func (r *reading) mergedAnswer(ctx context.Context, w http.ResponseWriter, seg string) (document, docAnswer, error) {
	p := formats.Path{Path: r.l.document(seg)}
	d, ok := documentOf(p)
	if !ok {
		return document{}, docAnswer{}, r.absent()
	}
	m, err := r.rq.Host.Resolver().Metadata(ctx, r.rq, p, classifyClient(p.Path), "")
	if err != nil {
		return document{}, docAnswer{}, err
	}
	x, err := decodeVirtual(m.Bytes)
	if err != nil {
		return document{}, docAnswer{}, err
	}
	switch {
	case !x.Found && m.Partial:
		return document{}, docAnswer{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"A remote member of this repository could not be asked, and no other member holds "+r.l.ref.String()+".",
			errs.WithHeader("Cache-Status", m.CacheStatus))
	case !x.Found:
		return document{}, docAnswer{}, r.absent()
	}
	if m.CacheStatus != "" {
		w.Header().Set("Cache-Status", m.CacheStatus)
	}
	return d, x.answer(d), nil
}

// handleVirtual answers a JSON document of a reference on a virtual repository (R-CONAN-021), once the caller may read the reference.
func (r *reading) handleVirtual(ctx context.Context, w http.ResponseWriter, seg string) error {
	d, a, err := r.mergedAnswer(ctx, w, seg)
	if err != nil {
		return err
	}
	if (d.kind == docLatest || d.kind == docRevisions) && len(a.revisions) == 0 {
		return r.absent()
	}
	body, err := a.render(d.kind)
	if err != nil {
		return err
	}
	return writeJSON(w, r.rq, body)
}

// handleVirtualBinaries answers the binary search of a virtual repository: of a recipe revision the union over the members, of a reference
// that of the virtual's latest recipe revision (R-CONAN-021).
func (r *reading) handleVirtualBinaries(ctx context.Context, w http.ResponseWriter) error {
	if r.l.rrev == "" {
		_, latest, err := r.mergedAnswer(ctx, w, segLatest)
		if err != nil {
			return err
		}
		if len(latest.revisions) == 0 {
			return r.absent()
		}
		r.l.rrev = latest.revisions[0].Revision
	}
	_, a, err := r.mergedAnswer(ctx, w, segSearch)
	if err != nil {
		return err
	}
	if size(a.binaries) > maxBinaryBytes {
		return binariesTooLarge(r.l.rrev)
	}
	body, err := renderBinaries(a.binaries)
	if err != nil {
		return err
	}
	return writeJSON(w, r.rq, body)
}

// virtualFile answers a file of a revision on a virtual repository, once the caller may read it: the engine's walk of the tiers (a local
// member's item, a remote member's stored file, a fetch through a remote member whose upstream lists the revision), so the file comes from
// the member that holds it; a file below metadata/ is the first member's that has one (FirstMatch). A HEAD of a recipe revision's
// conanfile.py is a probe of the member that serves it (R-REPO-065).
func virtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	name, v, p := l.ref.Name, l.ref.VersionText(), formats.Path{Path: l.stored(l.file)}
	if view := formats.DocumentView(rq); view != nil && (!view.Package(name) || !view.Version(name, v)) {
		return notFound("file " + p.Path)
	}
	info := (&Format{}).Classify(p)
	if l.kind() == fileMetadata {
		m, err := rq.Host.Resolver().Metadata(ctx, rq, p, info, "")
		if err != nil {
			return err
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		return writeBody(w, rq, mediaArchive, m.Bytes)
	}
	if err := rq.Host.Resolver().Artifact(ctx, rq, p, info, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && l.isRecipe() && l.kind() == fileNamed {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: v, Files: []formats.Path{{Path: l.stored(manifest.FileName)}, p}})
	}
	return nil
}

// virtualSearch is the recipe search of a virtual repository (R-CONAN-021): each member the caller may read is searched as a request made
// for it, a local member over its rows, a remote member through its upstream with what it holds (searchUpstream), the local members first
// and each tier by position, and each reference is named once. A name a claim, a pin rule or a pattern of the virtual repository keeps away
// from a member is not taken from it (R-REPO-023), and a remote member is not asked for a pattern that spells one (R-CUR-002). One name, of
// a hit or of a pattern, is judged exactly (nameKept). A remote member that could not be asked leaves the answer partial. The members are
// planned anywhere in each (the search's PathInfo.NameFiltered): a caller whose grants name packages searches a member as it would
// directly, and readable keeps the hits to those packages.
func virtualSearch(ctx context.Context, rq *formats.Request, st Store, p refs.Pattern) ([]refs.Ref, bool, error) {
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, (&Format{}).Classify(rq.Path))
	if err != nil || !plan.Admitted || len(plan.Members) == 0 {
		return nil, false, err
	}
	members := slices.Clone(plan.Members)
	slices.SortStableFunc(members, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	keys := make([]qname.Repo, len(members))
	for i, m := range members {
		keys[i] = m.Member.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, keys)
	if err != nil {
		return nil, false, err
	}
	var out []refs.Ref
	seen := map[refs.Ref]bool{}
	partial := false
	for _, m := range members {
		found, cut, err := searchMember(ctx, rq, st, p, m, scope.Shape(m.Member.Name))
		if err != nil {
			return nil, false, err
		}
		partial = partial || cut
		kept := map[string]bool{}
		for _, r := range found {
			if seen[r] {
				continue
			}
			away, asked := kept[r.Name]
			if !asked {
				if away, err = nameKept(ctx, rq, m.Member, r.Name); err != nil {
					return nil, false, err
				}
				kept[r.Name] = away
			}
			if !away {
				seen[r] = true
				out = append(out, r)
			}
		}
		if len(out) > maxReferences {
			return nil, false, searchTooLarge()
		}
	}
	return out, partial, nil
}

// nameKept reports whether the configuration in effect for the search keeps the recipes of exactly this name away from the member.
func nameKept(ctx context.Context, rq *formats.Request, member formats.RepoRef, name string) (bool, error) {
	return searchguard.KeepsName(ctx, rq, member, (&Format{}).Classify(rq.Path), name)
}

// searchMember is the search of one member of a virtual repository as a request made for it; partial says that a remote member answered
// without its upstream.
func searchMember(ctx context.Context, rq *formats.Request, st Store, p refs.Pattern, m formats.PlannedMember, shape formats.ReadShape) ([]refs.Ref, bool, error) {
	if shape == formats.ReadNone {
		return nil, false, nil
	}
	mrq, err := memberRequest(rq, m.Member.Name)
	if mrq == nil || err != nil {
		return nil, false, err
	}
	all := shape == formats.ReadAll
	if m.Tier == formats.TierLocal {
		found, err := searchRows(ctx, mrq, st, p, all)
		return found, false, err
	}
	if name := oneName(p); name != "" {
		if away, err := nameKept(ctx, rq, m.Member, name); err != nil || away {
			return nil, false, err
		}
	}
	away, err := keptAway(ctx, rq, m.Member, p)
	if err != nil {
		return nil, false, err
	}
	found, partial, err := searchUpstream(ctx, mrq, st, p, all, away)
	if errs.IsMemberFailure(err) && ctx.Err() == nil {
		return nil, true, nil
	}
	return found, partial, err
}

// memberRequest is the request made for the member of the virtual repository called name; nil where the repository has none.
func memberRequest(rq *formats.Request, name qname.Repo) (*formats.Request, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name == name {
			return rq.Member(&m)
		}
	}
	return nil, nil
}
