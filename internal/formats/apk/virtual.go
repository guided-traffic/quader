package apk

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/docstamp"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The virtual class (formats/alpine.md R-APK-018, R-APK-019, Q-APK-9, Q-APK-45 to Q-APK-50). An index of a virtual repository is the
// merge of its members' files of the same directory (merge.go), signed with the virtual repository's own key; a package file is served
// from the member whose entry the merge kept. The core resolves no path of it: the handlers plan the members, read their files and keep
// the merge in the replica's rendition cache, keyed by everything it was made of. An upload goes to the deploy target, which the
// dispatcher redirects it to (R-REPO-021).
//
//	GET <dir>/APKINDEX.tar.gz, Packages.adb ─▶ plan (members the caller reads, fill right) ─▶ per member its two files of <dir>:
//	                 a local's generated items (503 while one is withheld after a restore), a remote's stored indexes (fresh 600 s for a caller who may fill it, held to its keys)
//	                 ─▶ key: the members, their files' sums, settings, delivery rules, stored rows; the virtual's keys
//	                 ─▶ kept and its claim decisions unchanged: served; else merged, signed, kept unless a member was left out
//	GET <dir>/<name>-<version>.apk ─▶ the package's plan ─▶ the same merge ─▶ the member that won the name and version, if the plan has it
//	                 ─▶ else the merge over the plan's members, a remote's index as it is stored unless the caller may make it fetch the index
//	                 ─▶ no member lists it: the failure of a member of the plan that was left out, else the refusal of one whose delivery rules hold it back, else 404

// virtualFacts are the descriptor's rows of the class virtual (R-APK-001, R-APK-018).
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution: nothing is resolved by the core, so no path is merged
// (Strategy) and Merge and LocalDocument are never asked.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: no path is merged by the core; the handlers merge an index and serve a package from its member.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged by the core.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoCoreMerge()
}

// LocalDocument is never asked: the merged-metadata cache keeps no apk document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoCoreMerge()
}

// ArtifactPrefix: a package's files are not below one prefix per package.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoCoreMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The apk format merges its indexes in its own handlers, not in the core.")
}

// The Cache-Status of a merge a member was left out of (R-REPO-020): it is never kept.
const statusPartial = "quader; detail=partial"

// resolvedFromHeader names the member that served a package file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// virtualRenderVersion is part of a kept merge's key: a change of what the merge writes raises it.
const virtualRenderVersion = 3

// vfile is one index file of a member: whether it has it, what identifies its bytes, and how they are read.
type vfile struct {
	path  string
	found bool
	sum   [32]byte
	// id is a local file's item and modification, which the sum alone does not tell when a generation is published again.
	id   string
	size int64
	read func(ctx context.Context) ([]byte, error)
}

// vmember is one member of a directory's merge.
type vmember struct {
	pm  formats.PlannedMember
	mrq *formats.Request
	// set is a remote member's delivery rules, nil for none (R-CUR-003).
	set   *rules.Set
	files []vfile
	// fetches is whether the caller may make a remote member fetch its index; else the stored one is read.
	fetches bool
	// stored are the packages a remote member a caller may not fill stored in the directory, by name and version, with their identity:
	// its part lists them alone (R-AUTHZ-008); nil for every other member.
	stored map[string][]byte
	// failure is what left a remote member out (R-REPO-020).
	failure error
}

// vmerge is one request's merge of a directory.
type vmerge struct {
	f      *Format
	rq     *formats.Request
	st     Store
	dir    string
	family []string
	plan   *formats.VirtualPlan
	// indexes is the plan of the directory's index, whose fill right decides whether a remote member fetches its index.
	indexes *formats.VirtualPlan
	ms      []*vmember
	// exposed is what an endpoint with exposure rules lets into the merge from every member (exposedKeep, Q-APK-74); nil elsewhere.
	exposed func(apkfile.Info) bool
	keys    []string // the virtual repository's key files, the primary first
	// decisions are the answers of the claims, pin rules and patterns about each name in each member, in the order the merge asked them.
	decisions []decision
	asked     map[decisionKey]bool
	askErr    error
	// withheld is the refusal of a local member whose pair a restore's replay withholds (Q-ARCH-1534): the merge names what that pair names,
	// so no index is served from it. A package file still is: the merge names the member that serves it, and one that is gone is a 404 there.
	withheld error
}

// decision is one answer of searchguard.KeepsPackage about a name in a member (R-REPO-023): a kept merge is served only while every answer it
// was made under is the same, since a claim set by hand changes no member's file.
type decision struct {
	member int
	name   string
	away   bool
}

type decisionKey struct {
	member int
	name   string
}

// vresult is a directory's merge as it is served: the files of the family, which of them are refused as too large, the winners and
// whether it is partial.
type vresult struct {
	files    [][]byte
	tooLarge []bool
	winners  map[string]int
	partial  bool
	m        *vmerge
	// held is what a merge made for this request is charged for its files and winners; nil for a kept one, which the cache holds.
	held *workmem.Meter
}

// release gives back what the merge is charged, once its reader is done with it.
func (r *vresult) release() {
	if r.held != nil {
		r.held.Release()
	}
}

// handleVirtualIndex answers GET and HEAD of an index of a virtual repository (R-APK-018): the merge of its members' files of the
// directory, signed with its own key, with the ETag of its SHA-256 and the date of its bytes as Last-Modified, which apk's
// If-Modified-Since compares (Q-APK-47, serveDated). A member's detached `.adb.asc` signs the member's file, not the merge: a virtual repository
// serves none (Q-APK-48).
func (f *Format) handleVirtualIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, ap apkPath) error {
	gone := errs.NotFoundBecause("the directory has no index " + rq.Path.Path)
	if strings.HasSuffix(ap.file, ".asc") {
		return errs.NotFoundBecause("a virtual repository signs its indexes itself and serves no detached signature " + rq.Path.Path)
	}
	family := indexFamily(ap.file)
	res, err := f.virtualMerge(ctx, rq, ap.dir, family)
	if err != nil {
		return err
	}
	defer res.release()
	if res.m.withheld != nil {
		return res.m.withheld
	}
	at := slices.Index(family, ap.file)
	if res.tooLarge[at] {
		return mergeTooLarge(ap.dir, ap.file)
	}
	body := res.files[at]
	if body == nil {
		return res.m.plan.Unknown(gone)
	}
	status := ""
	if res.partial {
		status = statusPartial
	}
	return serveDated(ctx, rq, w, res.m.st, res.m.view(), status, ap.file, body)
}

// serveVirtualPackage answers GET and HEAD of a package file through a virtual repository (R-APK-019): from the member whose entry the
// merge of its directory kept (packageMember), so that its identity is the one the client checks. A package no member the caller may read
// it in lists is the one 404 of the package's own plan, the failure of such a member that could not be asked, or the refusal of one whose
// delivery rules hold it back (R-REPO-019 step 7). A local member serves its item, a remote one through its engine for a caller who may fill
// it with the package (a HEAD a probe), else from its cache.
func (f *Format) serveVirtualPackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter, ap apkPath) error {
	none := errs.NotFoundBecause("the repository holds no package file " + rq.Path.Path)
	if ap.name == "" {
		return none
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, f.Classify(rq.Path))
	if err != nil {
		return err
	}
	gone := plan.Unknown(none)
	m, instead, err := f.packageMember(ctx, rq, plan, ap)
	if err != nil {
		return err
	}
	if m == nil {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return cmp.Or(instead, gone)
	}
	return serveMember(ctx, rq, w, m, ap, gone)
}

// packageMember is the member that serves the package file of plan, the package's own plan: the one whose entry the directory's index
// keeps, the merge over the members whose index the caller may read. Where that merge names no member of the plan (a caller whose grants
// name packages reads no index), it is the one a second merge over the plan's members keeps (R-REPO-019 step 4); a first merge a member's
// failure ended is no answer about the others. A remote member fetches its index for neither unless the caller may make it fetch the index
// itself, as at the remote (Q-APK-29940). Where no member serves it, m is nil and instead is what answers in place of `404`, nil for none:
// the failure of a member of the plan that could not be asked (vresult.failed), else the refusal of one whose delivery rules hold the
// package back (delivering), R-REPO-019 step 7.
func (f *Format) packageMember(ctx context.Context, rq *formats.Request, plan *formats.VirtualPlan, ap apkPath) (m *vmember, instead, err error) {
	if !plan.Admitted {
		return nil, nil, nil
	}
	plan, refusal, err := delivering(rq, plan, ap)
	if err != nil || len(plan.Members) == 0 {
		return nil, refusal, err
	}
	family := indexFamily(IndexV2)
	indexes, err := f.indexPlan(ctx, rq, ap.dir, family)
	if err != nil {
		return nil, nil, err
	}
	covered := covers(indexes, plan)
	res, err := f.mergeOf(ctx, rq, indexes, indexes, ap.dir, family)
	switch {
	case err == nil:
		m, listed := res.member(ap, plan)
		res.release()
		if m != nil {
			return m, nil, nil
		}
		if !listed && covered {
			failure, err := res.failed(ctx, ap, plan)
			return nil, cmp.Or(failure, refusal), err
		}
	case ctx.Err() != nil || !errs.IsMemberFailure(err) || (covered && len(indexes.Members) == len(plan.Members)):
		return nil, nil, err
	}
	if res, err = f.mergeOf(ctx, rq, plan, indexes, ap.dir, family); err != nil {
		return nil, nil, err
	}
	m, _ = res.member(ap, plan)
	res.release()
	if m != nil {
		return m, nil, nil
	}
	failure, err := res.failed(ctx, ap, plan)
	return nil, cmp.Or(failure, refusal), err
}

// delivering is plan, the package's own, without the remote members whose delivery rules hold the package file back, and the refusal of the
// first of them, nil for none. The rules are asked before a member's index and its cache, so the refusal is the same whatever the member
// lists or stored (Q-REPO-2271); only a member of the plan is told. What an endpoint's view hides has no refusal.
func delivering(rq *formats.Request, plan *formats.VirtualPlan, ap apkPath) (rest *formats.VirtualPlan, refusal, err error) {
	if exposed := exposedKeep(rq.Endpoint); exposed != nil && !exposed(apkfile.Info{Name: ap.name, Version: ap.version}) {
		return plan, nil, nil
	}
	left := *plan
	left.Members = nil
	for _, pm := range plan.Members {
		if pm.Tier != formats.TierLocal {
			mrq, ok, err := memberRequest(rq, pm.Member.Name)
			if err != nil {
				return nil, nil, err
			}
			if ok {
				if held := formats.Undelivered(mrq, ap.name, ap.version, rules.KindArtifact); held != nil {
					refusal = cmp.Or(refusal, held)
					continue
				}
			}
		}
		left.Members = append(left.Members, pm)
	}
	return &left, refusal, nil
}

// failed is the answer for a package file the merge names in no member of plan, the package's own plan: the failure of the first member of
// the plan, in its order, that was left out and could hold the file for the caller; nil where none was. Only a member of the plan is told,
// so a failure says nothing of a member the caller may not read the package in. A member that would not let the version in if it answered
// (admits), and one the caller may not fill whose cache lacks the file, count as not having it (R-REPO-019 step 7, Q-APK-93770).
func (r *vresult) failed(ctx context.Context, ap apkPath, plan *formats.VirtualPlan) (failure, err error) {
	for _, pm := range plan.Members {
		i := slices.IndexFunc(r.m.ms, func(m *vmember) bool { return m.pm.Member.ID == pm.Member.ID && m.failure != nil })
		if i < 0 {
			continue
		}
		m := r.m.ms[i]
		admitted := r.m.admits(ctx, i, m, apkfile.Info{Name: ap.name, Version: ap.version})
		if r.m.askErr != nil {
			return nil, r.m.askErr
		}
		if !admitted {
			continue
		}
		if !pm.MayFill {
			if _, found, err := r.m.rq.Host.Remote().Cached(ctx, m.mrq, r.m.rq.Path); err != nil {
				return nil, err
			} else if !found {
				continue
			}
		}
		return m.failure, nil
	}
	return nil, nil
}

// member is the member whose entry the merge kept for the package file, with its place and fill right in plan; nil when no member of the
// plan is it. listed is whether the merge names the file at all.
func (r *vresult) member(ap apkPath, plan *formats.VirtualPlan) (m *vmember, listed bool) {
	at, ok := r.winners[entryKey(ap.name, ap.version)]
	if !ok {
		return nil, false
	}
	won := *r.m.ms[at]
	i := slices.IndexFunc(plan.Members, func(pm formats.PlannedMember) bool { return pm.Member.ID == won.pm.Member.ID })
	if i < 0 {
		return nil, true
	}
	won.pm = plan.Members[i]
	return &won, true
}

// covers reports whether every member of plan takes part in indexes with at least its fill right, so that a merge over plan names no
// package the merge over indexes does not name.
func covers(indexes, plan *formats.VirtualPlan) bool {
	return !slices.ContainsFunc(plan.Members, func(pm formats.PlannedMember) bool {
		return !slices.ContainsFunc(indexes.Members, func(ix formats.PlannedMember) bool {
			return ix.Member.ID == pm.Member.ID && (ix.MayFill || !pm.MayFill)
		})
	})
}

// serveMember serves a package file of the member whose entry the merge kept.
func serveMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m *vmember, ap apkPath, gone error) error {
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, m.pm.Member.Name.String())
	}
	out := mediaWriter{ResponseWriter: w}
	missing := func() error {
		w.Header().Del(resolvedFromHeader)
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return gone
	}
	if m.pm.Tier == formats.TierLocal || !m.pm.MayFill {
		var it formats.Item
		var found bool
		var err error
		source := formats.ResolvedLocal
		if m.pm.Tier == formats.TierLocal {
			it, found, err = rq.Host.Items().Stat(ctx, m.pm.Member, rq.Path)
		} else {
			source = formats.ResolvedCache
			it, found, err = rq.Host.Remote().Cached(ctx, m.mrq, rq.Path)
		}
		switch {
		case err != nil:
			return err
		case !found || it.Folder:
			return missing()
		}
		if source == formats.ResolvedCache {
			if err := rq.Host.Remote().Gate(ctx, m.mrq, rq.Path); err != nil {
				return err
			}
		}
		rq.Host.Resolver().Resolved(rq, source)
		return rq.Host.Items().Serve(ctx, m.mrq, out, it, formats.ServeStored)
	}
	_, stored, err := rq.Host.Remote().Cached(ctx, m.mrq, rq.Path)
	if err != nil {
		return err
	}
	if err := rq.Host.Remote().Artifact(ctx, m.mrq, rq.Path, formats.Digests{}, out); err != nil {
		w.Header().Del(resolvedFromHeader)
		return err
	}
	source := formats.ResolvedUpstream
	if stored {
		source = formats.ResolvedCache
	}
	rq.Host.Resolver().Resolved(rq, source)
	if rq.Method == http.MethodHead {
		m.mrq.Host.Remote().Probed(ctx, m.mrq, formats.Probe{Name: ap.name, Version: ap.version, Files: []formats.Path{rq.Path}})
	}
	return nil
}

// virtualMerge is the merge of the family's files of the directory dir over the members whose index the request's caller may read; the first
// failure when every one of them was left out.
func (f *Format) virtualMerge(ctx context.Context, rq *formats.Request, dir string, family []string) (*vresult, error) {
	plan, err := f.indexPlan(ctx, rq, dir, family)
	if err != nil {
		return nil, err
	}
	res, err := f.mergeOf(ctx, rq, plan, plan, dir, family)
	if err != nil {
		return nil, err
	}
	if first := res.m.allFailed(); first != nil {
		res.release()
		return nil, first
	}
	return res, nil
}

// indexPlan is the plan of the directory's index: the members whose index the caller may read, and which of them it may make fetch it.
func (f *Format) indexPlan(ctx context.Context, rq *formats.Request, dir string, family []string) (*formats.VirtualPlan, error) {
	p := formats.Path{Path: dir + "/" + family[0]}
	return rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
}

// mergeOf is the merge of the family's files of the directory dir over the members of the plan: kept when its key and its decisions
// are unchanged, made and kept otherwise; a merge a member was left out of is made on every request and never kept (R-REPO-020), and one
// every member was left out of names nothing (allFailed). indexes is the plan of the directory's index: a remote member it does not let the
// caller fill is read as it is stored.
func (f *Format) mergeOf(ctx context.Context, rq *formats.Request, plan, indexes *formats.VirtualPlan, dir string, family []string) (*vresult, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	vm := &vmerge{f: f, rq: rq, st: st, dir: dir, family: family, plan: plan, indexes: indexes, asked: map[decisionKey]bool{}, exposed: exposedKeep(rq.Endpoint)}
	if !plan.Admitted {
		return &vresult{files: make([][]byte, len(family)), tooLarge: make([]bool, len(family)), m: vm}, nil
	}
	if err := vm.collect(ctx); err != nil {
		return nil, err
	}
	keyFiles, err := st.Keys(ctx, rq.RepoRef().ID)
	if err != nil {
		return nil, err
	}
	for _, k := range keyFiles {
		vm.keys = append(vm.keys, k.Name, k.Public)
	}
	// The kept merge is read and written by Get and Put, not by the cache's Load (Q-ARCH-1360): a kept merge is served only after its
	// claim decisions are asked again (unpack), so a document Load shared would still be checked by each caller, and a merge a member
	// was left out of is never kept but would be shared with every request waiting on the key.
	partial := slices.ContainsFunc(vm.ms, func(m *vmember) bool { return m.failure != nil })
	if !partial {
		if kept, ok := rq.Host.Renditions().Get(vm.key()); ok {
			res, ok, err := vm.unpack(ctx, kept)
			if err != nil || ok {
				return res, err
			}
		}
	}
	res, err := vm.render(ctx)
	if err != nil {
		return nil, err
	}
	if res.partial {
		return res, nil
	}
	rq.Host.Renditions().Put(vm.key(), vm.pack(res)) // the key of what render read: it may have fetched a member's index again
	return res, nil
}

// collect reads the plan's members in the resolution order, local before remote and each in its position, with what identifies their
// files of the directory: a local member's generated items; a remote member's stored indexes, through its engine (fresh, revalidated or
// fetched) for a caller who may make it fetch them and from its cache otherwise. A remote member that cannot be asked is left out with the failure.
func (vm *vmerge) collect(ctx context.Context) error {
	pms := slices.Clone(vm.plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	for _, pm := range pms {
		mrq, ok, err := memberRequest(vm.rq, pm.Member.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		m := &vmember{pm: pm, mrq: mrq}
		if pm.Tier != formats.TierLocal {
			m.set = formats.Delivery(mrq)
			m.fetches = slices.ContainsFunc(vm.indexes.Members, func(ix formats.PlannedMember) bool { return ix.Member.ID == pm.Member.ID && ix.MayFill })
		}
		for _, name := range vm.family {
			vf, err := vm.file(ctx, m, vm.dir+"/"+name)
			if err != nil {
				if !leftOut(ctx, m, err) {
					return err
				}
				m.failure, m.files = err, nil
				break
			}
			m.files = append(m.files, vf)
		}
		if m.failure == nil && pm.Tier != formats.TierLocal && !pm.MayFill {
			if err := vm.storedOf(ctx, m); err != nil {
				return err
			}
		}
		vm.ms = append(vm.ms, m)
	}
	return nil
}

// leftOut reports whether a remote member is left out of the merge for err: its upstream failed or it cannot be read (R-REPO-020). A local
// member's error and a cancelled request fail the request.
func leftOut(ctx context.Context, m *vmember, err error) bool {
	return m.pm.Tier != formats.TierLocal && ctx.Err() == nil && errs.IsMemberFailure(err)
}

// file reads what identifies a member's file at path.
func (vm *vmerge) file(ctx context.Context, m *vmember, path string) (vfile, error) {
	h := vm.rq.Host
	p := formats.Path{Path: path}
	vf := vfile{path: path}
	if m.pm.Tier == formats.TierLocal {
		it, found, err := h.Items().Stat(ctx, m.pm.Member, p)
		if err != nil || !found || it.Folder {
			return vf, err
		}
		if err := indexhold.Check(ctx, h, ID, it.Ref, vm.dir); err != nil {
			if errs.KindOf(err) != errs.Unavailable {
				return vf, err
			}
			vm.withheld = err
		}
		vf.found, vf.size = true, it.Size
		vf.read = func(ctx context.Context) ([]byte, error) {
			rc, err := h.Items().Open(ctx, it)
			if err != nil {
				return nil, err
			}
			defer func() { _ = rc.Close() }()
			return io.ReadAll(io.LimitReader(rc, MaxDocumentBytes+1))
		}
		copy(vf.sum[:], it.Digests.SHA256)
		vf.id = strconv.FormatInt(it.Ref.ID, 10) + "@" + strconv.FormatInt(it.Modified.UnixNano(), 10)
		return vf, nil
	}
	// A caller who may not make the remote member fetch its index reads the stored one through the cache view, which never contacts the upstream and
	// never refuses (Q-APK-49): the index is a document of the remote's cache, not an artifact.
	mrq := m.mrq
	if !m.fetches {
		cv := *m.mrq
		cv.CacheView = true
		mrq = &cv
	}
	doc, err := vm.f.indexForm(ctx, mrq, p)
	switch {
	case isNotFound(err) || (err == nil && doc.Status.Negative):
		return vf, nil
	case err != nil:
		return vf, err
	}
	vf.take(doc)
	return vf, nil
}

// take makes a remote member's document the file.
func (vf *vfile) take(doc *formats.RemoteDocument) {
	vf.found, vf.sum, vf.size, vf.read = true, doc.Digest, doc.Size, doc.Bytes
}

// storedOf reads what a remote member stored of the directory, for a caller who may not fill it: its part lists those packages alone.
func (vm *vmerge) storedOf(ctx context.Context, m *vmember) error {
	pkgs, err := vm.st.DirIdentities(ctx, m.pm.Member.ID, vm.dir)
	if err != nil {
		return err
	}
	m.stored = make(map[string][]byte, len(pkgs))
	for _, p := range pkgs {
		m.stored[entryKey(p.Name, p.Version)] = p.Identity
	}
	return nil
}

// key is the kept merge's key: the virtual repository, its settings and keys, the directory and the family, and of each member in the
// resolution order its id, tier, fill right, settings, delivery rules, its files' sums and what it stored where that decides its part;
// the endpoint and its exposure fingerprint, whose view the merge lets in (R-EP-018).
func (vm *vmerge) key() formats.RenditionKey {
	h := sha256.New()
	field := func(s string) {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	field(vm.rq.Repo.Name.String())
	for _, k := range vm.keys {
		field(k)
	}
	for _, m := range vm.ms {
		field(strconv.FormatInt(m.pm.Member.ID, 10))
		field(strconv.Itoa(int(m.pm.Tier)) + "/" + strconv.FormatBool(m.pm.MayFill) + "/" + strconv.FormatInt(m.mrq.Repo.Serving, 10))
		field(m.set.Fingerprint())
		for _, vf := range m.files {
			field(vf.path + "/" + strconv.FormatBool(vf.found) + "/" + hex.EncodeToString(vf.sum[:]) + "/" + vf.id)
		}
		if m.stored != nil {
			names := make([]string, 0, len(m.stored))
			for k, id := range m.stored {
				names = append(names, k+"\x00"+hex.EncodeToString(id))
			}
			slices.Sort(names)
			field(strings.Join(names, "\n"))
		}
	}
	return formats.RenditionKey{
		Repo: vm.rq.RepoRef(), Variant: "virtual@" + vm.dir + "@" + vm.family[0] + "@" + hex.EncodeToString(h.Sum(nil)),
		Encoding: "identity", Settings: strconv.FormatInt(vm.rq.Repo.Serving, 10), RenderVersion: virtualRenderVersion,
		Endpoint: vm.rq.Endpoint.Name, Exposure: vm.rq.Endpoint.ExposureFingerprint,
	}
}

// render reads every member's files, holds a remote member's to its keys, and merges them. A remote member whose file does not read or
// that its keys no longer verify is left out (R-APK-016, R-REPO-020).
// The result is charged until its release.
func (vm *vmerge) render(ctx context.Context) (_ *vresult, err error) {
	signers, err := vm.st.Signers(ctx, vm.rq.RepoRef().ID)
	if err != nil {
		return nil, err
	}
	if len(signers) == 0 {
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The virtual repository has no primary signing key to sign its indexes with (R-APK-010).")
	}
	work := workmem.NewMeter(ctx, workStep)
	defer work.Release() // the merge below reads every member's entries
	var parts []mergePart
	var owners []int // the place in vm.ms of each part
	for i, m := range vm.ms {
		if m.failure != nil {
			continue
		}
		files, err := vm.read(ctx, m, work.Add)
		if err != nil {
			if !leftOut(ctx, m, err) {
				return nil, err
			}
			m.failure = err
			continue
		}
		parts, owners = append(parts, mergePart{files: files, keep: vm.keep(ctx, i, m)}), append(owners, i)
	}
	if vm.allFailed() != nil {
		return &vresult{files: make([][]byte, len(vm.family)), tooLarge: make([]bool, len(vm.family)), partial: true, m: vm}, nil
	}
	repo := vm.rq.Repo.Name.String()
	held := workmem.NewMeter(ctx, workStep)
	defer func() {
		if err != nil {
			held.Release()
		}
	}()
	mg, err := mergeDirectory(ctx, dirindex.Description(repo, vm.dir), vm.dir, vm.family, parts, signers, held.Add)
	if err == nil {
		err = vm.askErr
	}
	if err != nil {
		return nil, err
	}
	if mg.dropped > 0 {
		vm.log(ctx).Info("a virtual repository's merged index left out entries of a member that do not read, whose pkgname-spec differs from the "+
			"first member's, or with a line past the bound of an index's line",
			"repository", repo, "dir", vm.dir, "entries", mg.dropped)
	}
	if at := slices.Index(mg.tooLarge, true); at >= 0 {
		vm.log(ctx).Warn("an index of a virtual repository is refused: its members' packages together are more than the file's format holds",
			"repository", repo, "dir", vm.dir, "file", vm.family[at])
	}
	for k, part := range mg.winners {
		mg.winners[k] = owners[part]
	}
	res := &vresult{files: mg.files, tooLarge: mg.tooLarge, winners: mg.winners, m: vm, held: held}
	res.partial = slices.ContainsFunc(vm.ms, func(m *vmember) bool { return m.failure != nil })
	if res.partial {
		for _, m := range vm.ms {
			if m.failure != nil {
				vm.log(ctx).Warn("a remote member was left out of a virtual repository's merged index", "repository", repo, "dir", vm.dir,
					"member", m.pm.Member.Name.String(), "error", m.failure)
			}
		}
	}
	return res, nil
}

// view names the members the merge is made of and what the caller may do at each, part of the name its date is kept under (Q-APK-45390):
// callers who read different members each keep an order of dates of their own.
func (vm *vmerge) view() string {
	var b strings.Builder
	for _, m := range vm.ms {
		fmt.Fprintf(&b, "%d/%t/%t ", m.pm.Member.ID, m.pm.MayFill, m.fetches)
	}
	return b.String()
}

// serveDated answers an index made at a request, a virtual repository's merge or an endpoint's cut: dated through the data port when it is
// served, not when it was made, since a kept one may be served again after other bytes were (Q-APK-47, Q-APK-45390).
func serveDated(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, view, status, file string, body []byte) error {
	sum := sha256.Sum256(body)
	when, err := st.DocumentDate(ctx, docstamp.Of(rq, "", view), sum)
	if err != nil {
		return err
	}
	contentType := dirindex.MediaV3
	if file == IndexV2 {
		contentType = dirindex.MediaV2
	}
	return writeDoc(rq, w, sum, when, status, body, contentType)
}

// allFailed is the first failure when every member was left out, nil otherwise: the answer to a request for the index (R-REPO-019 step 7).
func (vm *vmerge) allFailed() error {
	var first error
	for _, m := range vm.ms {
		if m.failure == nil {
			return nil
		}
		if first == nil {
			first = m.failure
		}
	}
	return first
}

// read reads a member's files. What it reads and builds is charged with charge, which the caller gives back when it is done with the entries.
func (vm *vmerge) read(ctx context.Context, m *vmember, charge func(int64) error) ([]*indexFile, error) {
	out := make([]*indexFile, len(m.files))
	for j := range m.files {
		if !m.files[j].found {
			continue
		}
		var err error
		if out[j], err = readMember(ctx, m, &m.files[j], vm.family[j] != IndexV2, charge); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// charged reads the file once its bytes are charged.
func (vf *vfile) charged(ctx context.Context, charge func(int64) error) ([]byte, error) {
	if err := charge(min(vf.size, MaxDocumentBytes)); err != nil {
		return nil, err
	}
	return vf.read(ctx)
}

// readMember reads a file of a member: a local member's as Quader's own (readOwn); a remote member's stored index is held to the keys now in
// force before an entry of it is decoded (Q-APK-37, Q-APK-81). One they do not verify is fetched again (indexAgain) for a caller who may
// make the member fetch it; vf is then the fetched one.
func readMember(ctx context.Context, m *vmember, vf *vfile, v3 bool, charge func(int64) error) (*indexFile, error) {
	if m.pm.Tier == formats.TierLocal {
		doc, err := vf.charged(ctx, charge)
		if err != nil {
			return nil, err
		}
		return readOwn(doc, v3, charge)
	}
	frame, err := heldMember(ctx, m, vf, v3, charge)
	if notVerified(err) && m.fetches {
		doc, aerr := indexAgain(ctx, m.mrq, vf.path, vf.sum)
		if aerr != nil {
			return nil, aerr
		}
		if doc != nil {
			vf.take(doc)
			frame, err = heldMember(ctx, m, vf, v3, charge)
		}
	}
	if err != nil {
		return nil, err
	}
	return frame.decode(charge)
}

// heldMember opens a remote member's index and holds it to the keys now in force.
func heldMember(ctx context.Context, m *vmember, vf *vfile, v3 bool, charge func(int64) error) (*indexFrame, error) {
	doc, err := vf.charged(ctx, charge)
	if err != nil {
		return nil, err
	}
	if len(doc) > MaxDocumentBytes {
		return nil, indexTooLarge(int64(len(doc)))
	}
	frame, err := openIndex(doc, v3, indexLimits, charge)
	if err != nil {
		return nil, err
	}
	return frame, currentKeys(ctx, m.mrq, vf.path, vf.sum, func(keys upstreamKeys) error {
		_, err := frame.verify(keys)
		return err
	})
}

// admits reports whether the member at place i may contribute the package, whatever it holds: on an endpoint with exposure rules nothing its
// view hides (Q-APK-74); no name the claims, pin rules or patterns keep away from it (asked once per name and recorded), and no version a
// remote member's delivery rules hold back.
func (vm *vmerge) admits(ctx context.Context, i int, m *vmember, e apkfile.Info) bool {
	if vm.exposed != nil && !vm.exposed(e) {
		return false
	}
	return !vm.keptAway(ctx, i, e.Name) && (m.set == nil || m.set.Decide(e.Name, e.Version).Delivered)
}

// keep is what a member lets into the merge: what it may contribute (admits) and, for a caller who may not fill a remote member (by its fill
// action or an endpoint that does not fill), only a package it has stored with the identity the index names (Q-APK-49).
func (vm *vmerge) keep(ctx context.Context, i int, m *vmember) func(apkfile.Info) bool {
	return func(e apkfile.Info) bool {
		if !vm.admits(ctx, i, m, e) {
			return false
		}
		if m.stored != nil {
			id, ok := m.stored[entryKey(e.Name, e.Version)]
			return ok && bytes.Equal(id, e.Hash)
		}
		return true
	}
}

// keptAway asks once per name and member whether the claims, pin rules or patterns keep the name from the member at place i, and records
// the answer; an error is kept for the merge to return.
func (vm *vmerge) keptAway(ctx context.Context, i int, name string) bool {
	k := decisionKey{member: i, name: name}
	if away, ok := vm.asked[k]; ok {
		return away
	}
	away, err := searchguard.KeepsPackage(ctx, vm.rq, vm.ms[i].pm.Member, name)
	if err != nil {
		vm.askErr = cmp.Or(vm.askErr, err)
		return true
	}
	vm.asked[k] = away
	vm.decisions = append(vm.decisions, decision{member: i, name: name, away: away})
	return away
}

func (vm *vmerge) log(ctx context.Context) *slog.Logger {
	if vm.rq.Log != nil {
		return vm.rq.Log
	}
	return observability.LoggerFrom(ctx)
}

// pack is a merge as the rendition cache keeps it: its decisions, its winners and its files, each a length and
// its bytes; a file no member has is a length of -1, one refused as too large -2, so that the refusal costs no second merge.
func (vm *vmerge) pack(res *vresult) []byte {
	var b bytes.Buffer
	put := func(p []byte) {
		b.Write(binary.AppendVarint(nil, int64(len(p))))
		b.Write(p)
	}
	var d strings.Builder
	for _, x := range vm.decisions {
		d.WriteString(strconv.Itoa(x.member))
		if x.away {
			d.WriteString(" 1 ")
		} else {
			d.WriteString(" 0 ")
		}
		d.WriteString(x.name)
		d.WriteByte('\n')
	}
	put([]byte(d.String()))
	var wn strings.Builder
	for k, i := range res.winners {
		wn.WriteString(strconv.Itoa(i))
		wn.WriteByte(' ')
		wn.WriteString(k)
		wn.WriteByte('\n')
	}
	put([]byte(wn.String()))
	room := 0
	for _, f := range res.files {
		room += len(f) + binary.MaxVarintLen64
	}
	b.Grow(room) // the files are copied once
	for j, f := range res.files {
		switch {
		case res.tooLarge[j]:
			b.Write(binary.AppendVarint(nil, keptTooLarge))
		case f == nil:
			b.Write(binary.AppendVarint(nil, keptAbsent))
		default:
			put(f)
		}
	}
	return b.Bytes()
}

// What stands for the length of a file a kept merge does not hold.
const (
	keptAbsent   = -1
	keptTooLarge = -2
)

// unpack reads a kept merge; ok is false when one of its decisions is no longer the answer of the claims, pin rules and patterns, or the
// entry does not read, and the merge is made again.
func (vm *vmerge) unpack(ctx context.Context, kept []byte) (*vresult, bool, error) {
	var sections [][]byte
	var tooLarge []bool
	for len(kept) > 0 {
		n, k := binary.Varint(kept)
		if k <= 0 || n < keptTooLarge || n > int64(len(kept)-k) {
			return nil, false, nil
		}
		kept = kept[k:]
		tooLarge = append(tooLarge, n == keptTooLarge)
		if n < 0 {
			sections = append(sections, nil)
			continue
		}
		sections = append(sections, kept[:n:n])
		kept = kept[n:]
	}
	if len(sections) != 2+len(vm.family) {
		return nil, false, nil
	}
	ok, err := vm.valid(ctx, string(sections[0]))
	if err != nil || !ok {
		return nil, false, err
	}
	res := &vresult{winners: map[string]int{}, m: vm}
	for line := range strings.Lines(string(sections[1])) {
		i, k, found := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		at, err := strconv.Atoi(i)
		if !found || err != nil || at < 0 || at >= len(vm.ms) {
			return nil, false, nil
		}
		res.winners[k] = at
	}
	res.files, res.tooLarge = sections[2:], tooLarge[2:]
	return res, true, nil
}

// valid reports whether a kept merge's decisions are still the answers of the claims, pin rules and patterns.
func (vm *vmerge) valid(ctx context.Context, text string) (bool, error) {
	for line := range strings.Lines(text) {
		i, rest, ok1 := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		bit, name, ok2 := strings.Cut(rest, " ")
		at, err := strconv.Atoi(i)
		if !ok1 || !ok2 || err != nil || at < 0 || at >= len(vm.ms) {
			return false, nil
		}
		away, err := searchguard.KeepsPackage(ctx, vm.rq, vm.ms[at].pm.Member, name)
		if err != nil {
			return false, err
		}
		if away != (bit == "1") {
			return false, nil
		}
	}
	return true, nil
}

// memberRequest is the request made for the member of the virtual repository that key names; ok is false for a key that names none of
// its active local or remote members.
func memberRequest(rq *formats.Request, key qname.Repo) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name == key {
			if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
				return nil, false, nil
			}
			mrq, err := rq.Member(&m)
			return mrq, err == nil, err
		}
	}
	return nil, false, nil
}
