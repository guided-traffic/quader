package conda

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a client reads of a virtual repository (R-CONDA-017): the shard index of the names the choice takes from each member, a shard and a
// package file from the member a name is chosen from, and the classic index, built or merged from the members'. Every request
// passes the gate of the virtual repository's read first (R-AUTHZ-009 rule 1); a member's names are then shown to a caller whose read of
// the member depends on the package as that member's own indexes show them (Q-CONDA-37, Q-CONDA-47).

// The Cache-Status of an answer a member was left out of (R-REPO-020): it is never kept.
const statusPartial = "quader; detail=partial"

// resolvedFromHeader names the member that served a file or a shard (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// virtualGate is the read of the virtual repository's path and its view of the subdir; a path its patterns do not admit is 404.
func (f *Format) virtualGate(ctx context.Context, rq *formats.Request, cp condaPath) (*vview, error) {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: cp.path(), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, err
	}
	v, err := f.virtualView(ctx, rq, cp.subdir)
	if err != nil {
		return nil, err
	}
	if !v.plan.Admitted {
		return nil, v.plan.Unknown(notFound(cp.path()))
	}
	return v, nil
}

// partial marks an answer of a view a member was left out of.
func partial(w http.ResponseWriter, v *vview) {
	if v.partial {
		w.Header().Set("Cache-Status", statusPartial)
	}
}

// handleVirtualShardIndex is GET and HEAD of `<subdir>/repodata_shards.msgpack.zst` of a virtual repository (R-CONDA-017): the names the
// choice lists in the subdir, each with its member's shard's hash. A subdir in which a member has no shard index is 404, so the client
// reads the classic index; a platform subdir in which the caller is shown no name is 404 too, as a local repository's.
func (f *Format) handleVirtualShardIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	v, err := f.virtualGate(ctx, rq, cp)
	if err != nil {
		return err
	}
	if !v.c.shards {
		return errs.NotFoundBecause("a member of the virtual repository has no shard index of " + cp.subdir + ": its classic index lists the channel")
	}
	reads, err := v.reads(ctx, f, rq)
	if err != nil {
		return err
	}
	defer reads.release()
	if cp.subdir != noarch && !v.c.listed(reads.show()) {
		return notFound(cp.path())
	}
	partial(w, v)
	body, etag, changed, err := v.shardIndex(ctx, rq, cp, reads)
	switch {
	case err != nil:
		return err
	case body == nil:
		return notModified(w, etag, changed)
	}
	return writeIndex(w, rq.Method, mediaShardIndex, body, etag, changed)
}

// shardIndex is the virtual repository's shard index as the caller gets it, with its ETag and the time it states; the body is nil when the
// request names the ETag.
// A caller who reads every member whole gets the choice's. Any other gets the names it is shown: kept under its read sets of the members
// where it has them (Q-CONDA-60750), so that a 304 renders nothing, else made at the request, with the ETag of its bytes and without a time:
// the choice's moves with what the caller is not shown (R-EP-018). Either is written from the choice the request holds.
func (v *vview) shardIndex(ctx context.Context, rq *formats.Request, cp condaPath, reads vreads) (body []byte, etag string, changed time.Time, err error) {
	show, ifNone := reads.show(), rq.Header.Get("If-None-Match")
	changed = v.c.changed
	source := v.source("shard index", v.c.seen(show))
	shown := func(ctx context.Context) ([]byte, error) {
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		return v.c.index(work, cp.subdir, show, changed)
	}
	if show != nil {
		key, kept := filteredKey(rq, formats.RenditionKey{
			Repo: rq.RepoRef(), Variant: cp.path() + "@" + hex.EncodeToString(source[:]), Encoding: "identity", RenderVersion: RenderVersion,
		}, v.readSet(rq, reads))
		if kept {
			if etag = keyETag(key); ifNoneMatch(ifNone, etag) {
				return nil, etag, changed, nil
			}
			body, err = rq.Host.Renditions().Load(ctx, key, shown)
			return body, etag, changed, err
		}
		changed = time.Time{}
	}
	if show == nil {
		body, etag = v.c.body, choiceETag(source, v.c.sum[:])
	} else {
		if body, err = shown(ctx); err != nil {
			return nil, "", changed, err
		}
		etag = contentETag(body)
	}
	if ifNoneMatch(ifNone, etag) {
		return nil, etag, changed, nil
	}
	return body, etag, changed, nil
}

// choiceETag is the strong validator of an answer of a choice that is not kept: a hash of its source and of what distinguishes the answer.
func choiceETag(source [32]byte, what []byte) string {
	h := sha256.New()
	_, _ = h.Write(source[:])
	_, _ = h.Write(what)
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// memberRead is what the caller reads of one member of a view.
type memberRead struct {
	names nameFilter // nil: every name
	// files are the files of a local member the caller's filter decided and lets pass, for an index that lists files; nil for a member read
	// whole and for a remote one, whose names decide.
	files *namesRead
	// none says that the caller reads no name of the member: no index of it is read for a merge.
	none bool
	// mark is the read in a key: "*" for the member read whole, "-" for nothing of it, a remote member's read set as the host names it, a
	// local one's names the caller reads; nil where the caller's read scope states no read set. It is asked for a keyed answer alone.
	mark func() string
}

// vreads is what the caller reads of a view's members, each in its place. It is the one value the view's indexes are filtered by, their
// keys are made from and a shard is decided by, so no index lists a name whose shard the caller is refused. The zero value reads every
// member whole.
type vreads struct {
	members []memberRead
	// seal is the read scope's: what the members' marks stand in a key as (Q-ARCH-88660).
	seal func(text string) (string, bool)
}

// reads is the caller's read of the view's members: a name of a member passes when the caller may read it there as the member's own
// indexes decide it (callerFilter; remoteFilter's read set, else its question). The caller releases it once the answer ended.
func (v *vview) reads(ctx context.Context, f *Format, rq *formats.Request) (_ vreads, err error) {
	names := make([]qname.Repo, len(v.ms))
	for i, m := range v.ms {
		names[i] = m.pm.Member.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, names)
	if err != nil {
		return vreads{}, err
	}
	is := func(mark string) func() string { return func() string { return mark } }
	out := make([]memberRead, len(v.ms))
	defer func() {
		if err != nil {
			vreads{members: out}.release()
		}
	}()
	for i, m := range v.ms {
		repo := m.pm.Member.Name
		switch shape := scope.Shape(repo); {
		case shape == formats.ReadAll:
			out[i].mark = is("*")
		case shape != formats.ReadRows:
			out[i] = memberRead{names: func(string) bool { return false }, none: true, mark: is("-")}
		case m.local():
			st, err := hostPort(rq.Host)
			if err != nil {
				return vreads{}, err
			}
			read, err := f.callerFilter(ctx, m.mrq, st, v.subdir)
			if err != nil {
				return vreads{}, err
			}
			out[i] = memberRead{names: read.reads, files: read, mark: read.fingerprint}
		default:
			if set, ok := scope.ReadSet(repo); ok {
				out[i] = memberRead{names: set.Reads, mark: set.Fingerprint}
			} else {
				out[i].names = func(name string) bool { return scope.MayRead(repo, name, "") }
			}
		}
	}
	return vreads{members: out, seal: scope.Seal}, nil
}

// none reports whether the caller reads no name of the member.
func (r vreads) none(member int) bool { return member < len(r.members) && r.members[member].none }

// release gives back what the filters of the local members hold.
func (r vreads) release() {
	for _, m := range r.members {
		if m.files != nil {
			m.files.release()
		}
	}
}

// showsFile is shows for a record of an index that lists files.
func (r vreads) showsFile(member int, f condapkg.FileName) bool {
	if member >= len(r.members) {
		return true
	}
	m := r.members[member]
	if m.files != nil {
		return m.files.readsFile(f)
	}
	return m.names == nil || m.names(f.Name)
}

// shows says whether the caller sees a name chosen from the member.
func (r vreads) shows(member int, name string) bool {
	return r.members[member].names == nil || r.members[member].names(name)
}

// show is shows for an index, nil for a caller who reads every member whole.
func (r vreads) show() func(member int, name string) bool {
	if slices.ContainsFunc(r.members, func(m memberRead) bool { return m.names != nil }) {
		return r.shows
	}
	return nil
}

// readSet names the caller's reads of the view's members in the key of an index made for the caller, sealed by the host (Q-CONDA-60750); ""
// for one that is kept for no one: a member's read has no read set, a member was left out of the view, the read is Quader's own, or the
// host seals nothing.
func (v *vview) readSet(rq *formats.Request, reads vreads) string {
	if v.partial || formats.SystemRead(rq) || slices.ContainsFunc(reads.members, func(m memberRead) bool { return m.mark == nil }) {
		return ""
	}
	h := sha256.New()
	for i, m := range reads.members {
		hashText(h, strconv.FormatInt(v.ms[i].pm.Member.ID, 10))
		hashText(h, m.mark())
	}
	if sealed, ok := reads.seal(hex.EncodeToString(h.Sum(nil))); ok {
		return sealed
	}
	return ""
}

// handleVirtualShard is GET and HEAD of `<subdir>/<hex>.msgpack.zst` of a virtual repository (R-CONDA-017): the shard of a name from the
// member the choice takes the name from, the shard its index names or one of the name's earlier shards that member still serves (a local's
// of the last seven days, a remote's stored one). Any other hash is 404.
func (f *Format) handleVirtualShard(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok || cp.kind != kindShard {
		return notFound(rq.Path.Path)
	}
	v, err := f.virtualGate(ctx, rq, cp)
	if err != nil {
		return err
	}
	gone := notFound("shard " + cp.path())
	since := f.shardsSince()
	at, name, err := v.shardOwner(ctx, rq, cp, since)
	if err != nil || at < 0 {
		return firstErr(err, gone)
	}
	m := v.ms[at]
	reads, err := v.reads(ctx, f, rq)
	if err != nil {
		return err
	}
	shown := reads.shows(at, name)
	reads.release() // the shard is sent at its client's pace, and only the decision needs the filter
	if !shown {
		return gone
	}
	partial(w, v)
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, m.pm.Member.Name.String())
	}
	if m.local() {
		st, err := hostPort(rq.Host)
		if err != nil {
			return err
		}
		s, found, err := st.Shard(ctx, m.pm.Member.ID, cp.subdir, cp.hash, since)
		if err != nil || !found {
			w.Header().Del(resolvedFromHeader)
			return firstErr(err, gone)
		}
		return serveShard(w, rq, s)
	}
	return f.handleRemoteShard(ctx, m.mrq, w)
}

// firstErr is err, else alt.
func firstErr(err, alt error) error {
	if err != nil {
		return err
	}
	return alt
}

// shardOwner finds the member and the name of a shard's hash: the name the choice lists by it, else a name an earlier shard of a member
// held, replaced at or after since, that the choice takes from that member. at is -1 when no member's shard of a chosen name has the hash.
func (v *vview) shardOwner(ctx context.Context, rq *formats.Request, cp condaPath, since time.Time) (at int, name string, err error) {
	if n, ok := v.c.byHash[cp.hash]; ok {
		return v.c.picks[n].member, n, nil
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return -1, "", err
	}
	for i, m := range v.ms {
		var n string
		if m.local() {
			s, found, err := st.Shard(ctx, m.pm.Member.ID, cp.subdir, cp.hash, since)
			if err != nil {
				return -1, "", err
			}
			if !found {
				continue
			}
			n = s.Name
		} else if n, err = storedShardName(ctx, m, cp); err != nil {
			return -1, "", err
		}
		if p, ok := v.c.picks[n]; ok && n != "" && p.member == i && p.inSub {
			return i, n, nil
		}
	}
	return -1, "", nil
}

// storedShardName is the name of a shard a remote member stored by the hash, "" when it stored none: a stored shard holds one name's
// records (Q-CONDA-42).
func storedShardName(ctx context.Context, m *vmember, cp condaPath) (string, error) {
	it, found, err := m.mrq.Host.Remote().Cached(ctx, m.mrq, formats.Path{Path: cp.path()})
	if err != nil || !found {
		return "", err
	}
	rc, err := m.mrq.Host.Items().Open(ctx, it)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	body, err := readBounded(rc, maxShardBytes, "shard")
	if err != nil {
		return "", err
	}
	s, err := repodata.ReadShard(ctx, body, shardLimits())
	if untrusted.NoRoom(err) {
		return "", err
	}
	if err != nil {
		return "", nil // a shard Quader does not read is no chosen name's
	}
	for _, sec := range [][]repodata.ShardRecord{s.Packages, s.Conda} {
		for _, r := range sec {
			if fn, err := condapkg.ParseFileName(r.File); err == nil {
				return fn.Name, nil
			}
		}
	}
	return "", nil
}

// handleVirtualFile answers GET and HEAD of a package file through a virtual repository, whose read the caller passed (R-CONDA-017): from
// the member the choice of its subdir takes the file's name from, and only when the name's own plan (its claims and the caller's read on
// that member) admits the member; no other member is asked. A local member serves its item; a remote member through its engine for a
// caller who may fill it (a HEAD a probe), else from its cache.
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, cp condaPath) error {
	gone := notFound("package file " + cp.path())
	v, err := f.virtualView(ctx, rq, cp.subdir)
	if err != nil {
		return err
	}
	pk, chosen := v.c.picks[cp.file.Name]
	if !v.plan.Admitted || !chosen || !pk.inSub {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return v.plan.Unknown(gone)
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, f.Classify(rq.Path))
	if err != nil {
		return err
	}
	m := v.ms[pk.member]
	at := slices.IndexFunc(plan.Members, func(pm formats.PlannedMember) bool { return pm.Member.ID == m.pm.Member.ID })
	if !plan.Admitted || at < 0 {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return plan.Unknown(gone)
	}
	m.pm = plan.Members[at] // the fill right of the name's plan
	return f.serveMemberFile(ctx, rq, w, m, cp, gone)
}

// serveMemberFile serves a package file of the member a name is chosen from.
func (f *Format) serveMemberFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m *vmember, cp condaPath, gone error) error {
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, m.pm.Member.Name.String())
	}
	path := formats.Path{Path: cp.path()}
	out := fileWriter{ResponseWriter: w}
	missing := func() error {
		w.Header().Del(resolvedFromHeader)
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return gone
	}
	if m.local() || !m.pm.MayFill {
		var it formats.Item
		var found bool
		var err error
		if m.local() {
			it, found, err = rq.Host.Items().Stat(ctx, m.pm.Member, path)
		} else {
			it, found, err = rq.Host.Remote().Cached(ctx, m.mrq, path)
		}
		switch {
		case err != nil:
			return err
		case !found || it.Folder:
			return missing()
		}
		source := formats.ResolvedLocal
		if !m.local() {
			source = formats.ResolvedCache
			if err := rq.Host.Remote().Gate(ctx, m.mrq, path); err != nil {
				return err
			}
		}
		rq.Host.Resolver().Resolved(rq, source)
		return rq.Host.Items().Serve(ctx, m.mrq, out, it, formats.ServeStored)
	}
	_, stored, err := rq.Host.Remote().Cached(ctx, m.mrq, path)
	if err != nil {
		return err
	}
	if err := f.handleRemoteFile(ctx, m.mrq, w); err != nil {
		w.Header().Del(resolvedFromHeader)
		return err
	}
	source := formats.ResolvedUpstream
	if stored {
		source = formats.ResolvedCache
	}
	rq.Host.Resolver().Resolved(rq, source)
	return nil
}

// handleVirtualRepodata is GET and HEAD of `<subdir>/repodata.json` and `.json.zst` of a virtual repository (R-CONDA-017, R-CONDA-018): the
// build of the members' classic indexes (handlers_built.go) for a caller who reads every member whole. Any other request (a caller whose
// read of a member depends on the name, members that are not the build's, a member left out) gets the members' indexes merged for it, each
// record from the member its name is chosen from, shown as that member's indexes show it (serveMerged, Q-CONDA-8280). A platform subdir in
// which the caller is shown no name is 404.
func (f *Format) handleVirtualRepodata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	v, err := f.virtualGate(ctx, rq, cp)
	if err != nil {
		return err
	}
	reads, err := v.reads(ctx, f, rq)
	if err != nil {
		return err
	}
	defer reads.release()
	if cp.subdir != noarch && !v.c.listed(reads.show()) {
		return notFound(cp.path())
	}
	b, ok, err := f.virtualBuilt(ctx, rq, v, reads)
	if err != nil {
		return err
	}
	if !ok {
		return f.serveMerged(ctx, rq, w, cp, v, reads)
	}
	return serveBuild(ctx, rq, w, b, cp)
}

// serveMerged answers with the merge of the members' classic indexes of the view's subdir for a request the build does not serve
// (H-4130). It is kept as a filtered index is, also for a caller who reads its members whole. One that is kept for no one is written while
// it is sent, with a validator for a caller who reads its members whole and none for any other.
func (f *Format) serveMerged(ctx context.Context, rq *formats.Request, w http.ResponseWriter, cp condaPath, v *vview, reads vreads) error {
	show := reads.show()
	members, docs, err := f.classicMembers(ctx, rq, v, reads)
	if err != nil {
		return err
	}
	x := filteredIndex{
		subdir: cp.subdir, members: members, zst: cp.kind == kindRepodataZst, changed: v.c.changed, moved: func() bool { return v.moved },
	}
	partial(w, v)
	set := v.readSet(rq, reads)
	if set == "" && show != nil {
		return x.undated().stream(ctx, rq.Method, w, "")
	}
	source := v.source("merge", v.c.seen(show), docs)
	if set != "" {
		return x.serve(ctx, rq, w, cp, source, set, f.heldFiltered(), f.merges)
	}
	etag := choiceETag(source, []byte(cp.path()))
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, x.changed)
	}
	return x.stream(ctx, rq.Method, w, etag)
}

// classicMembers are the members of the request's merge of the view's subdir: a remote member's classic index looked up through its engine,
// for this request alone and before any render callers share. docs is the digest of the indexes found, each in its member's place: the names
// may be chosen by a member's shard index, so the choice's key names no classic index.
func (f *Format) classicMembers(ctx context.Context, rq *formats.Request, v *vview, reads vreads) (ms []repodata.Member, docs [32]byte, err error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, docs, err
	}
	h := sha256.New()
	ms, err = v.mergeMembers(st, reads, func(m *vmember) (func(context.Context) (io.ReadCloser, error), error) {
		var doc *formats.RemoteDocument
		var zst bool
		var err error
		if m.sub.how != heldNone { // a member that failed, or holds nothing of the subdir, adds nothing, as to the shard index
			doc, zst, err = f.classicDoc(ctx, m.mrq, v.subdir, false)
		}
		if err := noFill(err); err != nil {
			return nil, err
		}
		if doc == nil || doc.Status.Negative || doc.Open == nil {
			hashText(h, "")
			return nil, nil
		}
		hashText(h, hex.EncodeToString(doc.Digest[:])+" "+strconv.FormatBool(zst))
		return func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, zst) }, nil
	})
	return ms, [32]byte(h.Sum(nil)), err
}

// mergeMembers are the members of the merge of the view's subdir, the request's and the build's: each member's records of it (a local's
// from its rows, a remote's from the classic index remote opens) and what it keeps, the records of the names chosen from it that reads
// shows and, of a remote, that its rules deliver. A member the caller reads nothing of is not read.
func (v *vview) mergeMembers(st Store, reads vreads,
	remote func(m *vmember) (func(context.Context) (io.ReadCloser, error), error),
) ([]repodata.Member, error) {
	out := make([]repodata.Member, len(v.ms))
	for i, m := range v.ms {
		if reads.none(i) {
			continue
		}
		page := func(r rows.Revision) error {
			v.moved = v.moved || r.Revision != m.rev.Revision
			return nil
		}
		set := m.set
		out[i].Keep = func(fn condapkg.FileName) bool {
			p, ok := v.c.picks[fn.Name]
			return ok && p.member == i && p.inSub && reads.showsFile(i, fn) &&
				(set == nil || set.Decide(fn.Name, fn.Version).Delivered)
		}
		if !m.local() {
			var err error
			if out[i].Open, err = remote(m); err != nil {
				return nil, err
			}
			continue
		}
		out[i].Rows = &repodata.Rows{
			Names: func(yield func(string) bool) {
				for name, p := range v.c.picks {
					if p.member == i && p.inSub && !yield(name) {
						return
					}
				}
			},
			Read: func(ctx context.Context, t condapkg.Type, keep func(condapkg.FileName) bool, add func(repodata.Entry) error) error {
				return eachClassic(ctx, st, m.pm.Member.ID, v.subdir, t, page, keep, add)
			},
		}
	}
	return out, nil
}

// writeMerged writes the merge of the members' classic indexes of a subdir, compressed when zst, and returns the merge's counts of each
// member.
func writeMerged(ctx context.Context, w io.Writer, subdir string, members []repodata.Member, zst bool) ([]repodata.MergeStats, error) {
	out := w
	var zw io.WriteCloser
	if zst {
		var err error
		if zw, err = repodata.NewCompressor(w); err != nil {
			return nil, err
		}
		out = zw
	}
	cw := repodata.NewWriter(out, subdir)
	stats, err := repodata.Merge(ctx, cw, members, nil, untrusted.DefaultLimits())
	if err != nil {
		return nil, err
	}
	if err := cw.Close(); err != nil {
		return nil, err
	}
	if zw != nil {
		return stats, zw.Close()
	}
	return stats, nil
}
