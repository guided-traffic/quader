package maven

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// The virtual class (formats/maven.md R-MVN-016, R-MVN-017). An artifact's document is merged by the core's merged-metadata cache: a
// local member's part is its versions read from its rows (LocalDocument), a remote member's the upstream's document with the versions it
// holds; each version is taken from the first member in the resolution order that has it (Merge), and the handler keeps the versions the
// caller may read in that member (handlers_virtual.go). Every other read walks the plan's members itself, so that what it answers comes
// from one member or names each member's part by its order. Claims keep a remote member away from a local's artifact in the core's plan
// before anything is asked (R-REPO-023).
//
//	GET <g>/<a>/maven-metadata.xml  ─▶ the core: plan (claims first) ─▶ local members: LocalDocument (rows)
//	                                                                 └─▶ remote members: the upstream's document (+ held versions, rules,
//	                                                                     versionPolicy, a caller who may not fill: what it cached)
//	                                   Merge: per version the first member in (tier, position) ─▶ the handler: readable per member
//	GET <g>/maven-metadata.xml      ─▶ the plan's members in order: a local's plugins from its rows, a remote's from its upstream's
//	                                   document; per artifact the first member's, per prefix the first given (metadata.Render)
//	GET …/<base>-SNAPSHOT/maven-metadata.xml, <a>-<base>-SNAPSHOT[-<c>].<ext>
//	                                ─▶ the first member in order that has the snapshot version, whole (Q-MVN-16)
//	GET <g>/<a>/<v>/<file>          ─▶ the engine's walk of the tiers (Resolver.Artifact); a checksum file from the member that has its file
//	PUT …                           ─▶ the dispatcher sends it to the deploy target, a local member's deploy (R-REPO-021)

// Virtual returns the format's virtual adapter; the descriptor offers the class virtual with priority members because there is one
// (format.go).
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{f: f} }

// virtualAdapter is what the format contributes to the core's virtual resolution.
type virtualAdapter struct{ f *Format }

var _ formats.VirtualAdapter = virtualAdapter{}

// vdoc is a local member's part of an artifact's document and the merged versions, the documents the merged-metadata cache keeps. It
// names no caller: every caller of one plan shares it, and the handler decides each version for its caller in the member it comes from.
type vdoc struct {
	Versions []vversion `json:"versions"`
}

// vversion is one version of a vdoc: when its newest file was stored (a remote member's: its upstream's lastUpdated, a version it holds
// and no longer lists: its row's time) and, in a merged vdoc, the member it comes from.
type vversion struct {
	Version string    `json:"version"`
	Updated time.Time `json:"updated"`
	Member  string    `json:"member,omitempty"`
}

// artifactLevel is the artifact a path's document names at its artifact's level; ok is false for a path that has none (a group's
// folder alone, a file).
func artifactLevel(p string) (layout.Coordinates, bool) {
	lp, err := layout.Parse(p)
	if err != nil || lp.Kind != layout.KindDocument || lp.Document.Artifact.ArtifactID == "" {
		return layout.Coordinates{}, false
	}
	return lp.Document.Artifact, true
}

// Strategy: an artifact's document is merged over every member (R-MVN-016); everything else is read by the handlers' walks.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if _, ok := artifactLevel(p.Path); ok {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix: a remote keeps an artifact's files below `<g>/<a>/`, its versions' folders.
func (virtualAdapter) ArtifactPrefix(name string) string {
	g, a, ok := strings.Cut(name, ":")
	if !ok || g == "" || a == "" {
		return ""
	}
	return strings.ReplaceAll(g, ".", "/") + "/" + a + "/"
}

// LocalDocument renders a local member's part of an artifact's document from its rows (R-ARCH-015): every version that holds a live
// file, whatever the caller may read, which the handler decides. The revision is read before the rows, so a commit that raced the read
// can only make the recorded revision older than the document. A member without a live file of the artifact holds none.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	a, ok := artifactLevel(p.Path)
	if !ok {
		return nil, 0, false, nil
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, 0, false, err
	}
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, a.GroupID+":"+a.ArtifactID)
	if err != nil {
		return nil, 0, false, err
	}
	rev := revs[member.ID]
	files, err := st.LiveFiles(ctx, nil, member.ID, a.GroupID, a.ArtifactID, "")
	if err != nil || len(files) == 0 {
		return nil, rev, false, err
	}
	newest := map[string]time.Time{}
	for _, r := range files {
		if t, ok := newest[r.Version]; !ok || r.StoredAt.After(t) {
			newest[r.Version] = r.StoredAt
		}
	}
	d := vdoc{Versions: make([]vversion, 0, len(newest))}
	for v, t := range newest {
		d.Versions = append(d.Versions, vversion{Version: v, Updated: t.UTC()})
	}
	sortVersions(d.Versions)
	doc, err := json.Marshal(d)
	if err != nil {
		return nil, 0, false, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return doc, rev, true, nil
}

// Merge takes each version from the first part in the resolution order that has it, local members before remote ones and each tier in
// its position (R-REPO-020, R-MVN-016). A remote member's part is its upstream's document with the versions it holds that the document no
// longer names (Q-REPO-494), less the versions of the kind its versionPolicy does not take (R-MVN-005), the versions its delivery rules
// hold back (R-CUR-003) and, for a caller who may not fill it, the versions it has not cached (R-AUTHZ-008). A remote member whose
// document does not read is left out, with the versions it holds still listed (Q-REPO-500).
func (a virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	art, ok := artifactLevel(p.Path)
	if !ok {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The path is no merged document of the Maven format.")
	}
	pkg := art.GroupID + ":" + art.ArtifactID
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(x, y formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(x.Tier, y.Tier), cmp.Compare(x.Position, y.Position))
	})
	var res formats.MergeResult
	out := vdoc{Versions: []vversion{}}
	seen := map[string]bool{}
	for _, d := range ordered {
		vs, err := a.memberVersions(ctx, rq, pkg, d)
		if formats.LeavesOut(ctx, d, err) {
			cause := err
			if vs, err = heldVersions(ctx, rq, d.Member, pkg); err != nil {
				return formats.MergeResult{}, err
			}
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: cause, Held: len(vs) > 0})
		} else if err != nil {
			return formats.MergeResult{}, err
		}
		for _, v := range contributed(rq, pkg, d, vs) {
			if !seen[v.Version] {
				seen[v.Version] = true
				v.Member = d.Member.Name.String()
				out.Versions = append(out.Versions, v)
			}
		}
	}
	sortVersions(out.Versions)
	doc, err := json.Marshal(out)
	if err != nil {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	res.Doc = doc
	return res, nil
}

// memberVersions reads a member's part: a local member's versions as LocalDocument rendered them; a remote member's upstream document,
// read as the remote reads it (metadata.Read), dated by its lastUpdated, with the versions it holds besides. A remote document that does
// not read fails as the upstream's error, which leaves the member out.
func (a virtualAdapter) memberVersions(ctx context.Context, rq *formats.Request, pkg string, d formats.MemberDocument) ([]vversion, error) {
	if d.Tier == formats.TierLocal {
		var part vdoc
		if err := json.Unmarshal(d.Doc, &part); err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "A local member's part of the Maven format does not decode.", errs.WithCause(err))
		}
		return part.Versions, nil
	}
	up, err := metadata.Read(d.Doc, a.f.documentLimits())
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's document of "+pkg+" is no Maven metadata document.", errs.WithCause(err))
	}
	out := make([]vversion, 0, len(up.Versions))
	listed := map[string]bool{}
	for _, v := range up.Versions {
		listed[v] = true
		out = append(out, vversion{Version: v, Updated: up.LastUpdated})
	}
	held, err := heldVersions(ctx, rq, d.Member, pkg)
	if err != nil {
		return nil, err
	}
	for _, h := range held {
		if !listed[h.Version] {
			out = append(out, h)
		}
	}
	return out, nil
}

// heldVersions are the versions a remote member holds of an artifact, by their version rows, each dated by its row.
func heldVersions(ctx context.Context, rq *formats.Request, member formats.RepoRef, pkg string) ([]vversion, error) {
	rs, _, err := rq.Host.Packages().Versions(ctx, member, pkg)
	if err != nil {
		return nil, err
	}
	out := make([]vversion, 0, len(rs))
	for _, r := range rs {
		out = append(out, vversion{Version: r.Version, Updated: r.CreatedAt.UTC()})
	}
	return out, nil
}

// contributed keeps the versions of a member's part that the member may contribute: everything of a local member, which answers what it
// holds; of a remote member the versions of the kind it takes, which its delivery rules deliver, and for a caller who may not fill it
// only the versions it cached.
func contributed(rq *formats.Request, pkg string, d formats.MemberDocument, vs []vversion) []vversion {
	if d.Tier == formats.TierLocal {
		return vs
	}
	policy := memberPolicy(rq, d.Member)
	mr := formats.MemberDelivery(rq, d.Member)
	out := make([]vversion, 0, len(vs))
	for _, v := range vs {
		switch {
		case version.Check(v.Version) != nil, !policy.takes(v.Version):
		case mr != nil && !mr.Set.Decide(pkg, v.Version).Delivered:
		case d.Restricted && !d.CachedVersions[v.Version]:
		default:
			out = append(out, v)
		}
	}
	return out
}

// memberPolicy is the maven member of a member's repository document, found by its name among the virtual repository's members, as
// memberRequest finds a member; the defaults for a member the request does not carry.
func memberPolicy(rq *formats.Request, ref formats.RepoRef) settings {
	if rq != nil && rq.Repo != nil {
		for _, m := range rq.Repo.Members() {
			if m.Name == ref.Name {
				return settingsOf(m.Config)
			}
		}
	}
	return settingsOf(nil)
}

// sortVersions orders a part's versions by R-MVN-004's order, oldest first.
func sortVersions(vs []vversion) {
	slices.SortStableFunc(vs, func(a, b vversion) int { return version.Compare(a.Version, b.Version) })
}
