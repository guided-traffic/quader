package gomod

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// The virtual class (formats/go.md R-GO-014 to R-GO-016). A module's list is merged by the core's merged-metadata cache: a local member's
// part is its live versions read from the rows (LocalDocument), a remote member's the upstream's list it stored with the versions it holds;
// each version is taken from the first member in the resolution order that has it (Q-GO-16), and the handler keeps the versions the caller
// may read in that member (handlers_virtual.go). Claims keep a remote member away from a local module's path in the core's plan before
// anything is asked (R-REPO-023).
//
//	GET <emodule>/@v/list ─▶ the engine: plan (claims first) ─▶ local members: LocalDocument (rows)
//	                                                         └─▶ remote members: the stored upstream list (+ held versions, rules, populate right)
//	                         Merge: per version the first member in (tier, position) ─▶ the handler: readable per member ─▶ the lines
//	GET @latest            ─▶ the merged list's newest by Q-GO-6 ─▶ its .info as below; nothing listed: the first member's @latest
//	GET @v/<v>.info        ─▶ the plan's members in order: a local's row, a remote's .info document or query, the first that has it
//	GET @v/<v>.mod, .zip   ─▶ the engine's walk of the tiers (Resolver.Artifact): a local's item, a remote's cache, a remote's fill
//	PUT @v/<v>.zip         ─▶ the dispatcher sends it to the deploy target, a local repository's publish (R-GO-016, R-REPO-021)
//	GET sumdb/<name>/…     ─▶ the first remote member that relays <name> (relay.go); a local member's module never leaves (R-GO-014)

// Virtual returns the format's virtual adapter; the descriptor offers the class virtual with priority members because there is one
// (format.go).
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// vlist is a local member's part and the merged list, the documents the merged-metadata cache keeps. It names no caller: every caller of
// one plan shares it, and the handler decides each version for its caller in the member it comes from.
type vlist struct {
	Versions []vversion `json:"versions"`
	// Known says that a remote member knows the module: the list answers 200 even when it names no version the caller may read, so that
	// the go command asks @latest (a module of pseudo-versions alone), where a module no member knows answers 404 (Q-GO-36).
	Known bool `json:"known,omitempty"`
}

// vversion is one version of a vlist; Member is the member a merged version comes from.
type vversion struct {
	Version string `json:"version"`
	Member  string `json:"member,omitempty"`
	// Copied marks a local member's version that is a copy of an upstream's, in the merged list one no remote member offers beside it.
	Copied bool `json:"copied,omitempty"`
}

// Strategy: a module's list is merged over every member (R-GO-015); every other path is the first member's that has it.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if c, ok := parse(p.Path); ok && c.kind == kindList {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix: a remote keeps a module's .mod and .zip files below `<emodule>/@v/`.
func (virtualAdapter) ArtifactPrefix(name string) string {
	e, err := modpath.Escape(name)
	if err != nil {
		return ""
	}
	return e + "/" + dirVersions + "/"
}

// LocalDocument renders a local member's part of a module's list from its rows (R-ARCH-015): every live version, pseudo-versions
// included, which @latest may need; whatever the caller may read, which the handler decides. The revision is read before the rows, so a
// commit that raced the read can only make the recorded revision older than the document. A member without a live version holds none.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	c, ok := parse(p.Path)
	if !ok || c.kind != kindList {
		return nil, 0, false, nil
	}
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, c.module)
	if err != nil {
		return nil, 0, false, err
	}
	rev := revs[member.ID]
	rs, _, err := rq.Host.Packages().Versions(ctx, member, c.module)
	if err != nil || len(rs) == 0 {
		return nil, rev, false, err
	}
	l := vlist{Versions: make([]vversion, len(rs))}
	for i, r := range rs {
		l.Versions[i] = vversion{Version: r.Version, Copied: r.Upstream}
	}
	sortVersions(l.Versions)
	doc, err := json.Marshal(l)
	if err != nil {
		return nil, 0, false, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return doc, rev, true, nil
}

// Merge takes each version from the first part in the resolution order that has it, local members before remote ones and each tier in
// its position (Q-GO-16). A remote member's part is its stored upstream list with the versions it holds that the list no longer names
// (Q-REPO-494), less the versions its delivery rules hold back (R-CUR-003) and, for a caller who may not fill it, the versions it has not
// cached (R-AUTHZ-008). A remote member whose list does not read is left out, with the versions it holds still listed (Q-REPO-500).
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	c, ok := parse(p.Path)
	if !ok || c.kind != kindList {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The path is no merged document of the Go format.")
	}
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(x, y formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(x.Tier, y.Tier), cmp.Compare(x.Position, y.Position))
	})
	var res formats.MergeResult
	out := vlist{Versions: []vversion{}}
	seen := map[string]int{} // the version's place in out
	for _, d := range ordered {
		vs, copied, err := memberVersions(ctx, rq, c.module, d)
		var cause error
		if formats.LeavesOut(ctx, d, err) {
			cause = err
			if vs, err = heldVersions(ctx, rq, d.Member, c.module); err != nil {
				return formats.MergeResult{}, err
			}
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: cause, Held: len(vs) > 0})
		} else if err != nil {
			return formats.MergeResult{}, err
		}
		vs = contributed(rq, c.module, d, vs)
		if d.Tier != formats.TierLocal && (len(vs) > 0 || (!d.Restricted && cause == nil)) {
			out.Known = true
		}
		for _, v := range vs {
			if i, ok := seen[v]; ok {
				out.Versions[i].Copied = out.Versions[i].Copied && copied[v]
				continue
			}
			seen[v] = len(out.Versions)
			out.Versions = append(out.Versions, vversion{Version: v, Member: d.Member.Name.String(), Copied: copied[v]})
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

// memberVersions reads a member's part: a local member's list as LocalDocument rendered it, and which of it are copies of an upstream's; a
// remote member's stored upstream list, read as the go command reads one, with the versions it holds besides. A remote list that is no
// list of lines (a NUL, bytes that are no UTF-8) fails as the upstream's error, which leaves the member out.
func memberVersions(ctx context.Context, rq *formats.Request, module string, d formats.MemberDocument) (vs []string, copied map[string]bool, err error) {
	if d.Tier == formats.TierLocal {
		var l vlist
		if err := json.Unmarshal(d.Doc, &l); err != nil {
			return nil, nil, errs.E(errs.Internal, errs.CodeInternal, "A local member's list of the Go format does not decode.", errs.WithCause(err))
		}
		vs, copied = make([]string, len(l.Versions)), map[string]bool{}
		for i, v := range l.Versions {
			vs[i], copied[v.Version] = v.Version, v.Copied
		}
		return vs, copied, nil
	}
	if !utf8.Valid(d.Doc) || slices.Contains(d.Doc, 0) {
		return nil, nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's list of "+module+" is no list of versions.")
	}
	held, err := heldVersions(ctx, rq, d.Member, module)
	if err != nil {
		return nil, nil, err
	}
	return withHeld(listed(d.Doc, module), held), nil, nil
}

// heldVersions are the versions a remote holds of a module, by their version rows.
func heldVersions(ctx context.Context, rq *formats.Request, member formats.RepoRef, module string) ([]string, error) {
	rs, _, err := rq.Host.Packages().Versions(ctx, member, module)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Version)
	}
	return out, nil
}

// contributed keeps the versions of a member's part that the member may contribute: everything of a local member; of a remote member
// the canonical versions its delivery rules deliver, and for a caller who may not fill it only the versions it cached.
func contributed(rq *formats.Request, module string, d formats.MemberDocument, vs []string) []string {
	if d.Tier == formats.TierLocal {
		return vs
	}
	mr := formats.MemberDelivery(rq, d.Member)
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		switch {
		case version.Check(module, v) != nil:
		case mr != nil && !mr.Set.Decide(module, v).Delivered:
		case d.Restricted && !d.CachedVersions[v]:
		default:
			out = append(out, v)
		}
	}
	return out
}

// sortVersions orders a list's versions by R-GO-004's order, oldest first.
func sortVersions(vs []vversion) {
	slices.SortStableFunc(vs, func(a, b vversion) int { return version.Compare(a.Version, b.Version) })
}

// isOffline reports whether a member's answer says that it may not ask its upstream for this caller (formats.ErrOffline): a miss of the
// member, which holds nothing the caller may have.
func isOffline(err error) bool { return errors.Is(err, formats.ErrOffline) }
