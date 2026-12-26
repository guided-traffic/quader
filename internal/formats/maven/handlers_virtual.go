package maven

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// What a client reads of a virtual repository (R-MVN-016): a file from the engine's walk of the tiers; an artifact's document from the
// versions the core merged, each decided for the caller in the member it comes from; a group's plugin prefixes and a snapshot version's
// document from the plan's members in the resolution order. A remote member that does not take the kind of version of the path is
// skipped, as it answers 404 for it (R-MVN-005); a local member answers what it holds, as it does when it is addressed. Every handler
// first decides the read on the virtual repository, on the coordinate the local class decides.

// handleVirtualFile answers a file of the layout, its signature and their checksum files on a virtual repository (R-MVN-016): the
// engine's walk of the tiers after the plan's claims (a local member's item, a remote member's cached file, a fill through a remote
// member, whose BeforeArtifact checks the upstream's `.sha1` and skips a kind of version the member does not take); a checksum file from
// the member that has its file. A HEAD of a file is a probe (R-REPO-065).
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, lp layout.Path) error {
	p, file := lp.String(), lp.String()
	if lp.Checksum != "" {
		file = strings.TrimSuffix(p, "."+lp.Checksum)
	}
	target := formats.Target{Package: lp.File.Package(), Version: lp.File.Version, Path: file, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if lp.Checksum != "" {
		return f.virtualChecksum(ctx, rq, w, file, lp.File.Version, sidecar.Algorithm(lp.Checksum))
	}
	cp := formats.Path{Path: p}
	if err := rq.Host.Resolver().Artifact(ctx, rq, cp, f.Classify(cp), w); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{
			Name: lp.File.Package(), Version: lp.File.Version, Files: []formats.Path{{Path: leadPOM(lp.File)}},
		})
	}
	return nil
}

// virtualChecksum answers a checksum file of a file through a virtual repository (R-MVN-012, R-MVN-016): the digest of the first member
// that stores the file, the local members first and then the remote members' caches; where none stores it, the remote members the
// caller may fill in order, each answering as a remote does before its file is stored (the upstream's checksum file). A checksum file
// whose file no member has answers 404. A remote member whose delivery rules refuse the file is passed over (Q-CUR-440).
func (f *Format) virtualChecksum(ctx context.Context, rq *formats.Request, w http.ResponseWriter, file, v string, alg sidecar.Algorithm) error {
	ms, plan, err := f.planMembers(ctx, rq, file)
	if err != nil {
		return err
	}
	fp := formats.Path{Path: file}
	for _, local := range []bool{true, false} {
		for _, m := range ms {
			if (m.pm.Tier == formats.TierLocal) != local || !m.takes(v) || f.undelivered(m.rq, file) != nil {
				continue
			}
			var it formats.Item
			var ok bool
			if local {
				it, ok, err = rq.Host.Items().Stat(ctx, m.pm.Member, fp)
			} else if it, ok, err = rq.Host.Remote().Cached(ctx, m.rq, fp); lost(err) {
				continue
			}
			if err != nil {
				return err
			}
			if ok && !it.Folder {
				writeDigest(rq, w, alg, it.Digests)
				return nil
			}
		}
	}
	walk, err := walkMembers(ctx, rq, ms, func(m vmember) error {
		if m.pm.Tier == formats.TierLocal || !m.pm.MayFill || !m.takes(v) {
			return notFound()
		}
		return f.remoteChecksum(ctx, m.rq, w, file, alg)
	})
	if err != nil || walk.served != nil {
		return err
	}
	return walk.unserved(plan, notFound())
}

// handleVirtualDocument answers a maven-metadata.xml and its checksum files on a virtual repository (R-MVN-016):
//
//	a snapshot version's folder ─▶ the first member that has the version, its document whole (snapshotSource)
//	else, or nothing there      ─▶ the artifact's level: the merged versions the caller may read (virtualVersions)
//	                               + the group's level: the plan's members' plugins in order (virtualPlugins) ─▶ metadata.Render
//
// A checksum file is the digest of the same bytes; a level with nothing to list is 404, or the failure of a member that could not be
// asked, since "not found" would be false about a version it may hold; what the others list beside such a failure is answered with the
// partial mark (Cache-Status `quader; detail=partial`, Q-MVN-37).
func (f *Format) handleVirtualDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, lp layout.Path) error {
	p := lp.String()
	target := formats.Target{Package: rq.Params.Get(paramPackage), Version: lp.Document.Snapshot.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	d, err := authorizeDocument(ctx, rq, lp.Document, target)
	if err != nil {
		return err
	}
	docPath := path.Join(d.Folder, layout.MetadataName)
	var body []byte
	var status string
	var failure error
	if s := d.Snapshot; s.ArtifactID != "" {
		src, found, err := f.snapshotSource(ctx, rq, s)
		switch {
		case err != nil && !errs.IsMemberFailure(err):
			return err
		case err != nil:
			failure = err
		case found:
			if body, err = src.document(s); err != nil {
				return err
			}
		}
	}
	if body == nil {
		var err error
		body, status, err = f.virtualMerged(ctx, rq, d, docPath)
		if err != nil {
			return cmp.Or(failure, err)
		}
		if failure != nil { // the member that may hold the snapshot version could not be asked
			status = statusPartial
		}
	}
	if status != "" {
		w.Header().Set("Cache-Status", status)
	}
	if lp.Checksum != "" {
		writeDigest(rq, w, sidecar.Algorithm(lp.Checksum), digestsOf(body))
		return nil
	}
	return writeDocument(w, rq, body)
}

// virtualMerged renders the artifact's and the group's levels of a folder through a virtual repository and returns the merge's
// Cache-Status. A level whose members all answer "not found" lists nothing; a member's failure is the answer only when nothing is listed,
// and otherwise marks the answer partial (R-REPO-020), as the core marks a merge it left a member out of.
func (f *Format) virtualMerged(ctx context.Context, rq *formats.Request, d layout.Document, docPath string) ([]byte, string, error) {
	var doc metadata.Document
	var status string
	var missing, failure error
	partial := false
	if a := d.Artifact; a.ArtifactID != "" {
		vs, st, err := f.virtualVersions(ctx, rq, a, docPath)
		switch {
		case errs.KindOf(err) == errs.NotFound:
			missing = err
		case errs.IsMemberFailure(err) || errs.IsRuleRefusal(err):
			failure, partial = err, errs.IsMemberFailure(err)
		case err != nil:
			return nil, "", err
		}
		doc.Artifact, status = &metadata.Artifact{GroupID: a.GroupID, ArtifactID: a.ArtifactID, Versions: vs}, st
	}
	if d.Group != "" {
		ps, err := f.virtualPlugins(ctx, rq, d.Group, docPath)
		switch {
		case errs.IsMemberFailure(err):
			failure, partial = cmp.Or(failure, err), true
		case err != nil:
			return nil, "", err
		}
		doc.Plugins = ps
	}
	body, err := metadata.Render(doc)
	switch {
	case errors.Is(err, metadata.ErrEmpty):
		return nil, "", cmp.Or(failure, missing, notFound())
	case err != nil:
		return nil, "", errs.E(errs.Internal, errs.CodeInternal, "maven: the members' versions render no document", errs.WithCause(err))
	}
	if partial {
		status = statusPartial
	}
	return body, status, nil
}

// statusPartial is the Cache-Status of a document a member that could not be asked is missing from (R-REPO-020, R-REPO-047): a client
// or a cache in front of it must not take it as whole.
const statusPartial = "quader; detail=partial"

// virtualVersions are the versions of an artifact's merged document the caller may read, each in the member it comes from, and the
// merge's Cache-Status (R-REPO-020: a partial merge says so).
func (f *Format) virtualVersions(ctx context.Context, rq *formats.Request, a layout.Coordinates, docPath string) ([]metadata.Version, string, error) {
	cp := formats.Path{Path: docPath}
	m, err := rq.Host.Resolver().Metadata(ctx, rq, cp, f.Classify(cp), "")
	if err != nil {
		return nil, "", err
	}
	var merged vdoc
	if err := json.Unmarshal(m.Bytes, &merged); err != nil {
		return nil, "", errs.E(errs.Internal, errs.CodeInternal, "A merged document of the Maven format does not decode.", errs.WithCause(err))
	}
	var order []string
	byMember := map[string][]metadata.Version{}
	for _, v := range merged.Versions {
		if _, ok := byMember[v.Member]; !ok {
			order = append(order, v.Member)
		}
		byMember[v.Member] = append(byMember[v.Member], metadata.Version{Version: v.Version, Updated: v.Updated})
	}
	var out []metadata.Version
	for _, key := range order {
		mrq, ok, err := memberRequest(rq, key)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			continue // a member the repository no longer has
		}
		kept, err := readableVersions(ctx, mrq, a, byMember[key])
		if err != nil {
			return nil, "", err
		}
		out = append(out, kept...)
	}
	return out, m.CacheStatus, nil
}

// virtualPlugins are a group's plugin prefixes through a virtual repository (R-MVN-016): the plan's members in order, a local member's
// as its own document lists them (its rows), a remote member's as its upstream's document names them, filtered as a remote's own
// document is; for a caller who may not fill a remote member, only the plugins whose main JAR it stored. Per artifact the first member's
// entry stands; metadata.Render then keeps the first of a prefix. A remote member that could not be asked is passed over and its failure
// returned beside the plugins of the others.
func (f *Format) virtualPlugins(ctx context.Context, rq *formats.Request, group, docPath string) ([]metadata.Plugin, error) {
	ms, _, err := f.planMembers(ctx, rq, docPath)
	if err != nil {
		return nil, err
	}
	var out []metadata.Plugin
	var failure error
	seen := map[string]bool{}
	for _, m := range ms {
		ps, err := f.memberPlugins(ctx, m, group, docPath)
		switch {
		case err == nil:
		case ctx.Err() != nil:
			return nil, err
		case errs.IsMemberMiss(err) || isOffline(err):
			continue
		case errs.IsMemberFailure(err):
			failure = cmp.Or(failure, err)
			continue
		default:
			return nil, err
		}
		for _, p := range ps {
			if !seen[p.ArtifactID] {
				seen[p.ArtifactID] = true
				out = append(out, p)
			}
		}
	}
	return out, failure
}

// memberPlugins are one member's plugin prefixes of a group.
func (f *Format) memberPlugins(ctx context.Context, m vmember, group, docPath string) ([]metadata.Plugin, error) {
	st, err := hostPort(m.rq.Host)
	if err != nil {
		return nil, err
	}
	if m.pm.Tier == formats.TierLocal {
		return plugins(ctx, m.rq, st, group)
	}
	doc, err := m.rq.Host.Remote().Metadata(ctx, m.rq, formats.Path{Path: docPath}, "")
	if err != nil || doc.Status.Negative {
		return nil, err
	}
	raw, err := documentBytes(ctx, doc, docPath)
	if err != nil {
		return nil, err
	}
	up, err := metadata.Read(raw, f.documentLimits())
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+docPath+" is no Maven metadata document.", errs.WithCause(err))
	}
	ps := up.Plugins
	if !m.pm.MayFill {
		jars, err := st.GroupJARs(ctx, m.pm.Member.ID, group)
		if err != nil {
			return nil, err
		}
		ps = slices.DeleteFunc(slices.Clone(ps), func(p metadata.Plugin) bool {
			return !slices.ContainsFunc(jars, func(r rows.File) bool { return r.ArtifactID == p.ArtifactID })
		})
	}
	return remotePlugins(ctx, m.rq, group, ps)
}

// snapshot is what a member holds of a snapshot version: its upstream's document as written (a remote member the caller may fill), or
// the live files of its rows the caller may read (a local member, a remote one's stored builds).
type snapshot struct {
	raw   []byte
	up    *metadata.Upstream
	files []rows.File
}

// document is the snapshot version's document of the source: the upstream's bytes, or rendered from the files.
func (s snapshot) document(c layout.Coordinates) ([]byte, error) {
	if s.up != nil {
		return s.raw, nil
	}
	body, err := metadata.Render(metadata.Document{Snapshot: &metadata.Snapshot{
		GroupID: c.GroupID, ArtifactID: c.ArtifactID, Version: c.Version, Files: buildFiles(s.files),
	}})
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "maven: a member's builds render no document", errs.WithCause(err))
	}
	return body, nil
}

// build is the build of the source that a base-version name of the classifier and extension reads (R-MVN-008).
func (s snapshot) build(classifier, ext string) (layout.Build, bool) {
	if s.up != nil {
		return s.up.SnapshotBuild(classifier, ext)
	}
	b, ok := metadata.Newest(buildFiles(s.files), classifier, ext)
	return b.Build, ok
}

// snapshotSource is the member resolution picks for a snapshot version (R-MVN-016, Q-MVN-16): the first in the resolution order that
// has it. A local member has it when it holds a live file of it the caller may read; a remote member the caller may fill when its
// upstream's document of the version is a snapshot version's, else when it stored a build of it; a remote member the caller may not
// fill when it stored a build of it, which alone it then names (R-AUTHZ-008). found is false when no member has it; the error is then
// the failure of a member that could not be asked.
func (f *Format) snapshotSource(ctx context.Context, rq *formats.Request, s layout.Coordinates) (snapshot, bool, error) {
	docPath := path.Join(s.Folder(), layout.MetadataName)
	ms, plan, err := f.planMembers(ctx, rq, docPath)
	if err != nil {
		return snapshot{}, false, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return snapshot{}, false, err
	}
	var src snapshot
	walk, err := walkMembers(ctx, rq, ms, func(m vmember) error {
		if !m.takes(s.Version) {
			return notFound()
		}
		var upstream error
		if m.pm.Tier != formats.TierLocal && m.pm.MayFill {
			up, raw, err := f.upstreamSnapshot(ctx, m.rq, docPath)
			switch {
			case err == nil && up != nil:
				src = snapshot{raw: raw, up: up}
				return nil
			case err != nil && !errs.IsMemberMiss(err) && !errs.IsMemberFailure(err):
				return err
			}
			// An upstream without the version, or one that could not be asked: the builds the member stored still answer for it
			// (Q-REPO-494, Q-REPO-500).
			upstream = err
		}
		files, err := memberBuilds(ctx, m.rq, st, s)
		if err != nil || len(files) == 0 {
			return cmp.Or(err, upstream, notFound())
		}
		src = snapshot{files: files}
		return nil
	})
	switch {
	case err != nil:
		return snapshot{}, false, err
	case walk.served != nil:
		return src, true, nil
	case walk.failure != nil || walk.refusal != nil:
		return snapshot{}, false, walk.unserved(plan, nil)
	}
	return snapshot{}, false, nil
}

// upstreamSnapshot is a remote member's upstream document of a snapshot version, read as the remote reads it; nil when the upstream has
// none or its document at the path is no snapshot version's.
func (f *Format) upstreamSnapshot(ctx context.Context, rq *formats.Request, docPath string) (*metadata.Upstream, []byte, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: docPath}, "")
	if err != nil || doc.Status.Negative {
		return nil, nil, err
	}
	raw, err := documentBytes(ctx, doc, docPath)
	if err != nil {
		return nil, nil, err
	}
	up, err := metadata.Read(raw, f.documentLimits())
	if err != nil {
		return nil, nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+docPath+" is no Maven metadata document.", errs.WithCause(err))
	}
	if up.Snapshot == nil {
		return nil, nil, nil
	}
	return up, raw, nil
}

// memberBuilds are a member's live files of a snapshot version that the caller may read there and the request's view lets through.
func memberBuilds(ctx context.Context, rq *formats.Request, st Store, s layout.Coordinates) ([]rows.File, error) {
	pkg := s.GroupID + ":" + s.ArtifactID
	if view := formats.DocumentView(rq); view != nil && (!view.Package(pkg) || !view.Version(pkg, s.Version)) {
		return nil, nil
	}
	return readableFiles(ctx, rq, st, s.GroupID, s.ArtifactID, s.Version)
}

// virtualSnapshotName answers a snapshot's base-version name and its checksum files through a virtual repository (R-MVN-008,
// R-MVN-016): the build the snapshot version's document of the member resolution picks names for the classifier and extension, and that
// build's file from the engine's walk of the tiers, so that the file and the document that names it come from one member.
func (f *Format) virtualSnapshotName(ctx context.Context, rq *formats.Request, w http.ResponseWriter, lp layout.Path) error {
	file, p := lp.File, lp.String()
	target := formats.Target{Package: file.Package(), Version: file.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	src, found, err := f.snapshotSource(ctx, rq, file.Coordinates)
	if err != nil || !found {
		return cmp.Or(err, notFound())
	}
	ext := file.Extension
	if lp.Signature {
		ext += ".asc"
	}
	b, ok := src.build(file.Classifier, ext)
	if !ok {
		return notFound()
	}
	built := file
	built.Build = b
	bp := layout.Path{Kind: layout.KindFile, File: built, Signature: lp.Signature}.String()
	// The build's file is what is answered, so its own path is authorized too (R-AUTHZ-005).
	target.Path = bp
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if lp.Checksum != "" {
		return f.virtualChecksum(ctx, rq, w, bp, file.Version, sidecar.Algorithm(lp.Checksum))
	}
	cp := formats.Path{Path: bp}
	return rq.Host.Resolver().Artifact(ctx, rq, cp, f.Classify(cp), w)
}

// readableVersions keeps the versions of an artifact, in the order given, that the request may see and its caller may read: the view
// of its documents (formats.DocumentView: an endpoint's exposure, the repository's delivery rules) and the read of each version's POM,
// the file that is the version (FetchLeadFile).
func readableVersions(ctx context.Context, rq *formats.Request, a layout.Coordinates, vs []metadata.Version) ([]metadata.Version, error) {
	pkg := a.GroupID + ":" + a.ArtifactID
	view := formats.DocumentView(rq)
	if len(vs) == 0 || (view != nil && !view.Package(pkg)) {
		return nil, nil
	}
	kept := make([]metadata.Version, 0, len(vs))
	paths := make([]string, 0, len(vs))
	for _, v := range vs {
		if view != nil && !view.Version(pkg, v.Version) {
			continue
		}
		kept = append(kept, v)
		paths = append(paths, leadPOM(layout.File{Coordinates: layout.Coordinates{GroupID: a.GroupID, ArtifactID: a.ArtifactID, Version: v.Version}}))
	}
	if len(kept) == 0 {
		return nil, nil
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	out := kept[:0]
	for i, v := range kept {
		if allowed[i] {
			out = append(out, v)
		}
	}
	return out, nil
}

// vmember is a member of a plan with the request made for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

// takes reports whether the member answers a version of v's kind: a remote member answers 404 for the kind its versionPolicy does not
// take (R-MVN-005); a local member answers what it holds.
func (m vmember) takes(v string) bool {
	return m.pm.Tier == formats.TierLocal || settingsOf(m.rq.Repo.Config).takes(v)
}

// planMembers plans the request for the path and returns the members that take part in the resolution order (R-REPO-019): tier, then
// position. A path the repository's patterns or the claims keep away has none.
func (f *Format) planMembers(ctx context.Context, rq *formats.Request, p string) ([]vmember, *formats.VirtualPlan, error) {
	cp := formats.Path{Path: p}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, cp, f.Classify(cp))
	if err != nil || !plan.Admitted {
		return nil, plan, err
	}
	pms := slices.Clone(plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	ms := make([]vmember, 0, len(pms))
	for _, pm := range pms {
		mrq, ok, err := memberRequest(rq, pm.Member.Name.String())
		if err != nil {
			return nil, nil, err
		}
		if ok {
			ms = append(ms, vmember{pm: pm, rq: mrq})
		}
	}
	return ms, plan, nil
}

// memberRequest is the request made for the member of the virtual repository whose key is key; ok is false for a key that names none of
// its active local or remote members.
func memberRequest(rq *formats.Request, key string) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name.String() != key {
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

// walkResult is what a walk over the members found: the member that answered, or the failure and the refusal it met.
type walkResult struct {
	served  *vmember
	failure error
	refusal error
}

// walkMembers asks the members in order and stops at the first that answers: a miss (errs.IsMemberMiss, a remote that may not ask its
// upstream for the caller) goes on to the next, and so does a failure of a remote member (errs.IsMemberFailure), which is the answer when
// none serves; any other error ends the request. A walk is a resolution of the virtual repository and is counted by the tier that served
// it (R-REPO-047).
func walkMembers(ctx context.Context, rq *formats.Request, ms []vmember, try func(m vmember) error) (walkResult, error) {
	var res walkResult
	for i := range ms {
		err := try(ms[i])
		switch {
		case err == nil:
			res.served = &ms[i]
			source := formats.ResolvedLocal
			if ms[i].pm.Tier != formats.TierLocal {
				source = formats.ResolvedCache
			}
			rq.Host.Resolver().Resolved(rq, source)
			return res, nil
		case ctx.Err() != nil:
			return res, err
		case errs.IsMemberMiss(err) || isOffline(err):
			if res.refusal == nil && errs.IsRuleRefusal(err) {
				res.refusal = err
			}
		case errs.IsMemberFailure(err):
			res.failure = cmp.Or(res.failure, err)
		default:
			return res, err
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	return res, nil
}

// unserved is the answer of a walk that no member served: a member's failure first, then a refusal of a member's delivery rules, then
// the plan's not-found sentence or the format's own.
func (r walkResult) unserved(plan *formats.VirtualPlan, missing error) error {
	return cmp.Or(r.failure, r.refusal, plan.Unknown(missing))
}

// isOffline reports whether a member's answer says that it may not ask its upstream for this caller (formats.ErrOffline).
func isOffline(err error) bool { return errors.Is(err, formats.ErrOffline) }

// lost reports whether a remote member's cached file is lost (content_unavailable or blob_unreadable, Q-REPO-205): passed over as the engine's walk passes it.
func lost(err error) bool { return errs.ContentLost(err) }
