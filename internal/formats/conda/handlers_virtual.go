package conda

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a client reads of a virtual repository (R-CONDA-017): the shard index of the names the choice takes from each member, a shard and a
// package file from the member a name is chosen from, and the classic index merged from the members' while it is sent. Every request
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
// reads the classic index; a platform subdir no member lists a name in is 404 too, an empty subdir.
func (f *Format) handleVirtualShardIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	v, err := f.virtualGate(ctx, rq, cp)
	if err != nil {
		return err
	}
	switch {
	case !v.c.shards:
		return errs.NotFoundBecause("a member of the virtual repository has no shard index of " + cp.subdir + ": its classic index lists the channel")
	case cp.subdir != noarch && !v.c.listed():
		return notFound(cp.path())
	}
	show, err := v.show(ctx, rq)
	if err != nil {
		return err
	}
	body, sum := v.c.body, v.c.sum
	if show != nil {
		if body, err = v.c.index(cp.subdir, show); err != nil {
			return err
		}
		sum = sha256.Sum256(body)
	}
	etag := choiceETag(v.c.key, sum[:])
	partial(w, v)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, v.c.changed)
	}
	return writeIndex(w, rq.Method, mediaShardIndex, body, etag, v.c.changed)
}

// choiceETag is the strong validator of an answer of a choice: a hash of its key and of what distinguishes the answer.
func choiceETag(key string, what []byte) string {
	h := sha256.New()
	_, _ = io.WriteString(h, key)
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(what)
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// show is how the members' names are shown to the caller: nil for a caller who reads every member whole; else, per member, a name passes
// when the caller may read it there as the member's own indexes decide it (callerFilter, remoteFilter's question).
func (v *vview) show(ctx context.Context, rq *formats.Request) (func(member int, name string) bool, error) {
	names := make([]qname.Repo, len(v.ms))
	for i, m := range v.ms {
		names[i] = m.pm.Member.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, names)
	if err != nil {
		return nil, err
	}
	filters := make([]nameFilter, len(v.ms))
	all := true
	for i, m := range v.ms {
		switch scope.Shape(m.pm.Member.Name) {
		case formats.ReadAll:
		case formats.ReadRows:
			all = false
			if !m.local() {
				repo := m.pm.Member.Name
				filters[i] = func(name string) bool { return scope.MayRead(repo, name, "") }
				continue
			}
			st, err := hostPort(rq.Host)
			if err != nil {
				return nil, err
			}
			if filters[i], err = callerFilter(ctx, m.mrq, st, v.subdir); err != nil {
				return nil, err
			}
		default:
			all = false
			filters[i] = func(string) bool { return false }
		}
	}
	if all {
		return nil, nil
	}
	return func(member int, name string) bool { return filters[member] == nil || filters[member](name) }, nil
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
	if show, err := v.show(ctx, rq); err != nil || (show != nil && !show(at, name)) {
		return firstErr(err, gone)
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
	s, err := repodata.ReadShard(body, shardLimits())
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

// handleVirtualRepodata is GET and HEAD of `<subdir>/repodata.json` and `.json.zst` of a virtual repository (R-CONDA-017, R-CONDA-018):
// the build of the members' classic indexes (handlers_built.go), each record kept from the member its name is chosen from and, for a
// caller whose read depends on the name, shown as that member's indexes show it. A request whose members are not the build's, or that a
// member was left out of, gets the members' indexes merged while the answer is sent (H-4130); a caller who reads every member whole then
// gets a validator of the choice, any other caller none, as its index is made for it. A platform subdir no member lists a name in is 404.
func (f *Format) handleVirtualRepodata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	v, err := f.virtualGate(ctx, rq, cp)
	if err != nil {
		return err
	}
	if cp.subdir != noarch && !v.c.listed() {
		return notFound(cp.path())
	}
	show, err := v.show(ctx, rq)
	if err != nil {
		return err
	}
	b, ok, err := f.virtualBuilt(ctx, rq, v)
	if err != nil {
		return err
	}
	if ok {
		var keep func(condapkg.FileName) bool
		if show != nil {
			keep = func(fn condapkg.FileName) bool {
				p, ok := v.c.picks[fn.Name]
				return ok && show(p.member, fn.Name)
			}
		}
		return serveBuild(ctx, rq, w, b, cp, keep)
	}
	zst := cp.kind == kindRepodataZst
	etag := ""
	if show == nil {
		etag = choiceETag(v.c.key, []byte("classic "+cp.path()))
		if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			partial(w, v)
			return notModified(w, etag, v.c.changed)
		}
	}
	members, err := v.classicMembers(ctx, rq, show)
	if err != nil {
		return err
	}
	return v.serveMerged(ctx, rq.Method, w, etag, members, zst)
}

// serveMerged answers with the merge of the members' classic indexes of the view's subdir, written while it is sent.
func (v *vview) serveMerged(ctx context.Context, method string, w http.ResponseWriter, etag string, members []repodata.Member, zst bool) error {
	release, err := streamRoom(ctx, method, zst)
	if err != nil {
		return err
	}
	defer release()
	partial(w, v)
	indexHeaders(w, etag, v.c.changed)
	w.Header().Set("Content-Type", classicMedia(zst))
	w.WriteHeader(http.StatusOK)
	if method == http.MethodHead {
		return nil
	}
	_, err = writeMerged(ctx, w, v.subdir, members, zst)
	return err
}

// classicMembers are the members of the request's merge of the view's subdir: a remote member's classic index read through its engine.
func (v *vview) classicMembers(ctx context.Context, rq *formats.Request, show func(int, string) bool) ([]repodata.Member, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	return v.mergeMembers(st, show, func(m *vmember) (func(context.Context) (io.ReadCloser, error), error) {
		var doc *formats.RemoteDocument
		var zst bool
		var err error
		if m.failure == nil { // a member that failed is left out of the merge, as of the shard index
			doc, zst, err = classicDoc(ctx, m.mrq, v.subdir, false)
		}
		if err := noFill(err); err != nil {
			return nil, err
		}
		if doc == nil || doc.Status.Negative || doc.Open == nil {
			return nil, nil
		}
		return func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, zst) }, nil
	})
}

// mergeMembers are the members of the merge of the view's subdir, the request's and the build's: each member's records of it (a local's
// from its rows, a remote's from the classic index remote opens) and what it keeps, the records of the names chosen from it that show
// lets pass (nil: every name) and, of a remote, that its rules deliver.
func (v *vview) mergeMembers(st Store, show func(int, string) bool,
	remote func(m *vmember) (func(context.Context) (io.ReadCloser, error), error),
) ([]repodata.Member, error) {
	out := make([]repodata.Member, len(v.ms))
	for i, m := range v.ms {
		set := m.set
		out[i].Keep = func(fn condapkg.FileName) bool {
			p, ok := v.c.picks[fn.Name]
			return ok && p.member == i && p.inSub && (show == nil || show(i, fn.Name)) &&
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
				return eachClassic(ctx, st, m.pm.Member.ID, v.subdir, t, nil, keep, add)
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
