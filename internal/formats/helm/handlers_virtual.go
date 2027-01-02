package helm

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/index"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// What a client reads of a virtual repository (R-HELM-017): the index merged from its members' rows, and the archives and provenance files
// of the member whose entry the index took. An upload and a provenance file posted to the virtual repository are the deploy target's: the
// routes are of the class local, and the dispatcher redirects them (R-HELM-018, R-REPO-021).

// The Cache-Status of an index a member was left out of (R-REPO-020): it is never kept.
const statusPartial = "quader; detail=partial"

// resolvedFromHeader names the member that served a file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// vmember is one member of a virtual index: its plan, its request, the rules that narrow its part and how its rows are read.
type vmember struct {
	pm  formats.PlannedMember
	mrq *formats.Request
	// set is a remote member's delivery rules, nil for none (R-CUR-003).
	set *rules.Set
	// listing says that the part is a remote's upstream entries with what it stored; else the versions the member stored.
	listing bool
	// failure is what left a remote member out (R-REPO-020): its part is then what it stored (Q-REPO-494).
	failure error
	rev     rows.Revision
}

// handleVirtualIndex is GET and HEAD of `index.yaml` of a virtual repository (R-HELM-017): every version of every chart its members list,
// each from the first member in the resolution order that has it (Q-HELM-21), a chart the claims, pin rules or patterns keep away from a
// member not taken from that member (R-REPO-023), a remote member's part brought up to date first when the caller may fill it and its
// stored versions alone when not (R-AUTHZ-008), and an entry whose path the caller may not read in its member left out (R-AUTHZ-009).
//
// The plan decides each member anywhere in it (the index's PathInfo.NameFiltered, Q-HELM-43): a caller whose grants name charts takes
// each member it reads some charts of, and is shown those charts.
//
// A caller who reads the whole of every member gets the rendition every such caller gets, keyed by the members, their revisions and
// settings, and validated against the claims it was rendered under, so that a 304 costs a query per member; any other caller renders on
// every request, its ETag the key's with the body's digest, as a local index (Q-HELM-30, H-3321). An index a member was left out of is
// partial and never kept.
func (f *Format) handleVirtualIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: fileIndex, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	p := formats.Path{Path: fileIndex}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil {
		return err
	}
	if !plan.Admitted {
		return plan.Unknown(errs.E(errs.NotFound, errs.CodeNotFound, "The repository serves no index."))
	}
	ms, err := virtualMembers(ctx, rq, st, plan, true)
	if err != nil {
		return err
	}
	vi := &virtualIndex{rq: rq, st: st, ms: ms, ctxPath: contextPath(rq.Host.Links(rq).Repository())}
	return vi.serve(ctx, w)
}

// virtualMembers are the members of the plan in the resolution order, local before remote and each in its position, with their requests.
// With fresh, a remote member the caller may fill is brought up to date first, as its own index is (R-HELM-013); without, its part is the
// rows of its last fill. A member's fetch of its index decides the populate check anywhere in the member, as the plan decided MayFill
// for the index (formats.Request.WithRepositoryFill, Q-HELM-43); an archive's stays decided on its chart.
func virtualMembers(ctx context.Context, rq *formats.Request, st Store, plan *formats.VirtualPlan, fresh bool) ([]*vmember, error) {
	rq = rq.WithRepositoryFill()
	pms := slices.Clone(plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	ms := make([]*vmember, 0, len(pms))
	for _, pm := range pms {
		mrq, ok, err := memberRequest(rq, pm.Member.Name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		m := &vmember{pm: pm, mrq: mrq}
		if pm.Tier != formats.TierLocal {
			m.set = formats.Delivery(mrq)
			m.listing = pm.MayFill
			if pm.MayFill && fresh {
				if err := m.refresh(ctx, st); err != nil {
					return nil, err
				}
			}
		}
		ms = append(ms, m)
	}
	return ms, nil
}

// refresh brings a remote member's index up to date through the engine (fresh 600 s, its fill writing the rows that changed). An upstream
// without an index leaves the member's part what it stored. A member that cannot be asked, or whose index the object store never took
// (neverListed), is a failure, which leaves it out with what it stored; any other error fails the request.
func (m *vmember) refresh(ctx context.Context, st Store) error {
	doc, err := m.mrq.Host.Remote().Metadata(ctx, m.mrq, remoteIndexPath(), "")
	if err == nil {
		err = neverListed(ctx, st, m.pm.Member.ID, doc)
	}
	switch {
	case err != nil && ctx.Err() == nil && errs.IsMemberFailure(err):
		m.listing, m.failure = false, err
		return nil
	case err != nil:
		return err
	}
	m.listing = !doc.Status.Negative
	return nil
}

// memberRequest is the request made for the member of the virtual repository that key names; ok is false for a key that names none of
// its active members.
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

// virtualIndex is one request's index of a virtual repository.
type virtualIndex struct {
	rq      *formats.Request
	st      Store
	ms      []*vmember
	ctxPath string
	// decisions are the answers about each chart name in each member that the rendering asked (keep), in the order it asked them.
	decisions []decision
	asked     map[decisionKey]bool
	// narrow says that the caller does not read every member whole; newest is the latest upload time of the entries the rendering
	// wrote, the time of a narrow reader's index (Q-HELM-44).
	narrow bool
	newest time.Time
}

// decision is one answer of the claims, pin rules and patterns about a chart name in a member (searchguard.KeepsPackage, R-REPO-023); a kept
// rendition is served only while every answer it was rendered under is the same.
type decision struct {
	member int
	name   string
	away   bool
}

type decisionKey struct {
	member int
	name   string
}

// serve answers the index from its rendition, or renders it. The index of a caller who does not read every member whole is dated by the
// entries it lists and validated by its body, so that neither moves with a version that caller may not read (Q-HELM-44).
func (vi *virtualIndex) serve(ctx context.Context, w http.ResponseWriter) error {
	rq := vi.rq
	partial := slices.ContainsFunc(vi.ms, func(m *vmember) bool { return m.failure != nil })
	names := make([]qname.Repo, len(vi.ms))
	for i, m := range vi.ms {
		names[i] = m.pm.Member.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, names)
	if err != nil {
		return err
	}
	for _, n := range names {
		vi.narrow = vi.narrow || scope.Shape(n) != formats.ReadAll
	}
	all := !partial && !vi.narrow
	if all {
		for _, m := range vi.ms {
			rev, err := vi.st.Revision(ctx, m.pm.Member.ID)
			if err != nil {
				return err
			}
			m.rev = rev
		}
		key, changed := vi.key()
		if cached, ok := rq.Host.Renditions().Get(key); ok {
			text, body, ok := strings.Cut(string(cached), "\x00")
			valid, err := vi.valid(ctx, text, ok)
			if err != nil {
				return err
			}
			if etag, sealed := decidedETag(key, text, scope); valid && sealed {
				if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
					return notModified(w, etag, changed)
				}
				return writeIndex(w, rq.Method, []byte(body), etag, changed)
			}
		}
	}
	body, err := vi.render(ctx)
	if err != nil {
		return err
	}
	// The rows carry the revisions they were read at, which may be newer than the queries above: the rendering is keyed by its own.
	key, changed := vi.key()
	if vi.narrow {
		changed = vi.newest
	}
	etag := bodyETag(key, body)
	if all {
		text := vi.decisionText()
		if sealed, ok := decidedETag(key, text, scope); ok {
			rq.Host.Renditions().Put(key, append([]byte(text+"\x00"), body...))
			etag = sealed
		}
	}
	if partial {
		w.Header().Set("Cache-Status", statusPartial)
	}
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, changed)
	}
	return writeIndex(w, rq.Method, body, etag, changed)
}

// key is the rendition's key of the index (R-HELM-006 for a virtual repository): the virtual repository, its settings, the endpoint and
// the address, and of each member in the resolution order its id, its fill right, how its part is read, its revision, its settings and its
// delivery rules. changed is the newest of the members' revisions, the index's `generated` and Last-Modified. The key of a narrow
// reader's index leaves the revisions out: it validates that reader's index with the body's digest, which is what the reader sees.
func (vi *virtualIndex) key() (formats.RenditionKey, time.Time) {
	rq := vi.rq
	h := sha256.New()
	var changed time.Time
	for _, m := range vi.ms {
		rev := m.rev.Revision
		if vi.narrow {
			rev = 0
		}
		for _, s := range []string{
			strconv.FormatInt(m.pm.Member.ID, 10), strconv.Itoa(int(m.pm.Tier)), strconv.FormatBool(m.pm.MayFill), strconv.FormatBool(m.listing),
			strconv.FormatInt(rev, 10), strconv.FormatInt(m.mrq.Repo.Serving, 10), m.set.Fingerprint(),
		} {
			_, _ = io.WriteString(h, s)
			_, _ = h.Write([]byte{0})
		}
		if m.rev.ChangedAt.After(changed) {
			changed = m.rev.ChangedAt
		}
	}
	links := rq.Host.Links(rq)
	return formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: fileIndex + "@virtual@" + vi.ctxPath + "@" + hex.EncodeToString(h.Sum(nil)), Encoding: "identity",
		BaseURL: links.Base(), Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint,
		Settings: strconv.FormatInt(rq.Repo.Serving, 10), RenderVersion: RenderVersion,
	}, changed
}

// render reads every member's part, picks each version from the first member that has it and writes the entries the caller may read.
func (vi *virtualIndex) render(ctx context.Context) ([]byte, error) {
	vi.decisions, vi.asked = nil, map[decisionKey]bool{}
	parts := make([][]ventry, len(vi.ms))
	for i := range vi.ms {
		part, err := vi.part(ctx, i)
		if err != nil {
			return nil, err
		}
		parts[i] = part
	}
	if len(vi.ms) > 0 && !slices.ContainsFunc(vi.ms, func(m *vmember) bool { return m.failure == nil }) &&
		!slices.ContainsFunc(parts, func(p []ventry) bool { return len(p) > 0 }) {
		// No member could be asked and none holds a version (Q-REPO-500): the first failure answers.
		return nil, vi.ms[0].failure
	}
	entries, err := vi.readable(ctx, pick(parts))
	if err != nil {
		return nil, err
	}
	_, changed := vi.key()
	vi.newest = time.Time{}
	for i := range entries {
		if t := entries[i].row.UploadedAt; t.After(vi.newest) {
			vi.newest = t
		}
	}
	if vi.narrow {
		changed = vi.newest
	}
	var buf bytes.Buffer
	iw := index.NewWriter(&buf, index.Header{Generated: changed, ContextPath: vi.ctxPath})
	prev := ""
	for i := range entries {
		e, err := entryOf(&entries[i].row)
		if err != nil {
			return nil, err
		}
		if e.name != prev {
			if err := iw.Chart(e.name); err != nil {
				return nil, err
			}
			prev = e.name
		}
		if err := iw.Entry(&e.e); err != nil {
			return nil, err
		}
	}
	if err := iw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// part reads the rows of the member at place i: a local member's versions, a remote member's upstream entries with what it stored, or what
// a remote member stored alone, for a caller who may not fill it, for a member left out and for an upstream without an index. A chart kept
// away from the member and a version its delivery rules hold back are not in it. The claims are asked after the rows are read: the answer
// may be read from the database, and the rows' transaction holds a connection.
func (vi *virtualIndex) part(ctx context.Context, i int) ([]ventry, error) {
	m := vi.ms[i]
	read := vi.st.IndexRows
	if m.listing && m.failure == nil {
		read = vi.st.RemoteIndexRows
	}
	var (
		out     []ventry
		changed time.Time
	)
	err := read(ctx, m.pm.Member.ID, func(r rows.Revision) error {
		out = out[:0]
		m.rev, changed = r, r.ChangedAt
		return nil
	}, func(r *rows.IndexRow) error {
		e, ok := entryAt(r, i)
		if !ok || !delivers(m.set, e.row.Name, e.canon) {
			return nil
		}
		if e.row.UploadedAt.IsZero() {
			e.row.UploadedAt = changed // a remote's entry without `created`: the time of the fill that read it
		}
		out = append(out, e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, e := range out {
		away, err := vi.keptAway(ctx, i, e.row.Name)
		if err != nil {
			return nil, err
		}
		if !away {
			kept = append(kept, e)
		}
	}
	clear(out[len(kept):])
	return kept, nil
}

// keptAway asks whether the claims, pin rules or patterns keep a chart from the member at place i, once per chart and member, and records
// the answer.
func (vi *virtualIndex) keptAway(ctx context.Context, i int, name string) (bool, error) {
	k := decisionKey{member: i, name: name}
	if away, ok := vi.asked[k]; ok {
		return away, nil
	}
	away, err := searchguard.KeepsPackage(ctx, vi.rq, vi.ms[i].pm.Member, name)
	if err != nil {
		return false, err
	}
	vi.asked[k] = away
	vi.decisions = append(vi.decisions, decision{member: i, name: name, away: away})
	return away, nil
}

// decisionText is the decisions as a kept rendition carries them: a line `<member> <0|1> <name>` each.
func (vi *virtualIndex) decisionText() string {
	var b strings.Builder
	for _, d := range vi.decisions {
		b.WriteString(strconv.Itoa(d.member))
		if d.away {
			b.WriteString(" 1 ")
		} else {
			b.WriteString(" 0 ")
		}
		b.WriteString(d.name)
		b.WriteByte('\n')
	}
	return b.String()
}

// decidedETag is the validator of a kept index: of its key and of the decisions text it was rendered under. They name the charts that are
// kept away, so they are sealed (Q-ARCH-88660). ok is false where the host has no key: such an index is kept for no one.
func decidedETag(k formats.RenditionKey, text string, scope formats.ReadScope) (etag string, ok bool) {
	k.ReadSet, ok = scope.Seal("helm claim answers\x00" + text)
	return keyETag(k, nil), ok
}

// valid reports whether a kept rendition's decisions are still the answers of the claims, pin rules and patterns: a claim set or removed
// by hand changes no member's revision. ok is false for an entry without decisions, which is not valid.
func (vi *virtualIndex) valid(ctx context.Context, text string, ok bool) (bool, error) {
	if !ok {
		return false, nil
	}
	for line := range strings.Lines(text) {
		i, rest, ok1 := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		bit, name, ok2 := strings.Cut(rest, " ")
		at, err := strconv.Atoi(i)
		if !ok1 || !ok2 || err != nil || at < 0 || at >= len(vi.ms) {
			return false, nil
		}
		away, err := searchguard.KeepsPackage(ctx, vi.rq, vi.ms[at].pm.Member, name)
		if err != nil {
			return false, err
		}
		if away != (bit == "1") {
			return false, nil
		}
	}
	return true, nil
}

// readable keeps the picked entries whose archive the caller may read in the member each comes from (R-AUTHZ-005, R-AUTHZ-009): a path
// pattern of a grant on a member decides that member's entries, whatever another member allows. Each member's paths are decided in batches.
func (vi *virtualIndex) readable(ctx context.Context, entries []ventry) ([]ventry, error) {
	keep := make([]bool, len(entries))
	for i, m := range vi.ms {
		var at []int
		var paths []string
		flush := func() error {
			if len(paths) == 0 {
				return nil
			}
			allowed, err := vi.rq.Host.PathsAllowed(ctx, m.mrq, formats.ActionRead, paths)
			if err != nil {
				return err
			}
			for j, k := range at {
				keep[k] = allowed[j]
			}
			at, paths = at[:0], paths[:0]
			return nil
		}
		for k := range entries {
			if entries[k].member != i {
				continue
			}
			at = append(at, k)
			paths = append(paths, ArchivePath(entries[k].row.Name, entries[k].row.Display))
			if len(paths) == filterBatch {
				if err := flush(); err != nil {
					return nil, err
				}
			}
		}
		if err := flush(); err != nil {
			return nil, err
		}
	}
	out := entries[:0]
	for k, e := range entries {
		if keep[k] {
			out = append(out, e)
		}
	}
	return out, nil
}

// handleVirtualFile answers GET and HEAD of a chart archive or its provenance file through a virtual repository (R-HELM-017), whose read
// the caller passed: from the member whose entry the index takes for the version, so that the archive is the one whose digest the index
// states. The plan of the chart names the members the caller may read it in, after the claims; the first in the resolution order that
// lists the version serves it: a local member its item, a remote member through its engine for a caller who may fill it (a HEAD of an
// archive a probe), else from its cache. A provenance file comes from the same member or not at all. Where nobody lists the version, the
// first failure of a member whose index could not be brought up to date is the answer, else 404 (R-REPO-019 step 7).
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, a archive, p string) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	path := formats.Path{Path: p}
	gone := notFound(a.file)
	if p != ArchivePath(a.name, a.version) {
		gone = errs.NotFoundBecause("the repository holds no provenance file " + a.file + suffixProvenance)
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, path, f.Classify(path))
	if err != nil {
		return err
	}
	if !plan.Admitted {
		return plan.Unknown(gone)
	}
	ms, err := virtualMembers(ctx, rq, st, plan, false)
	if err != nil {
		return err
	}
	ver := canonical(a.version)
	for pass := 0; pass < 2; pass++ {
		for _, m := range ms {
			stored, lists, err := memberLists(ctx, st, m, a.name, ver)
			if err != nil {
				return err
			}
			if lists {
				return serveMember(ctx, rq, w, m, path, a, stored, gone)
			}
		}
		// No member's rows list the version: a remote the caller may fill whose index was never read, or was purged, reads it now, as a
		// request to the remote itself would (R-HELM-013), and the walk runs once more.
		again := false
		for _, m := range ms {
			if m.pm.MayFill && m.failure == nil && pass == 0 {
				if err := m.refresh(ctx, st); err != nil {
					return err
				}
				again = true
			}
		}
		if !again {
			break
		}
	}
	rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
	for _, m := range ms {
		if m.failure != nil {
			return m.failure // the member may have the version (R-REPO-019 step 7)
		}
	}
	return plan.Unknown(gone)
}

// memberLists reports whether a member's part of the index lists a version (R-HELM-017), and whether the member stored it: a local
// member's live version; of a remote member a version it stored or, for a caller who may fill it, one its upstream's index lists, which
// its delivery rules deliver.
func memberLists(ctx context.Context, st Store, m *vmember, name, ver string) (stored, lists bool, err error) {
	if m.pm.Tier != formats.TierLocal && !delivers(m.set, name, ver) {
		return false, false, nil
	}
	v, found, err := st.Version(ctx, nil, m.pm.Member.ID, name, ver)
	switch {
	case err != nil:
		return false, false, err
	case found && v.State == rows.StateLive:
		return true, true, nil
	}
	if m.pm.Tier == formats.TierLocal || !m.listing { // a failed refresh cleared listing
		return false, false, nil
	}
	_, found, err = st.RemoteEntry(ctx, nil, m.pm.Member.ID, name, ver)
	return false, found, err
}

// serveMember serves a file of the member whose entry the index takes. stored says that the member holds the version.
func serveMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m *vmember, path formats.Path, a archive, stored bool, gone error) error {
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, m.pm.Member.Name.String())
	}
	out := immutableWriter{w}
	missing := func() error {
		w.Header().Del(resolvedFromHeader)
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return gone
	}
	if m.pm.Tier == formats.TierLocal || !m.pm.MayFill {
		var it formats.Item
		var found bool
		var err error
		if m.pm.Tier == formats.TierLocal {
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
		if m.pm.Tier != formats.TierLocal {
			source = formats.ResolvedCache
			if err := rq.Host.Remote().Gate(ctx, m.mrq, path); err != nil {
				return err
			}
		}
		rq.Host.Resolver().Resolved(rq, source)
		return rq.Host.Items().Serve(ctx, m.mrq, out, it, formats.ServeStored)
	}
	source := formats.ResolvedUpstream
	if stored {
		source = formats.ResolvedCache
	}
	if err := rq.Host.Remote().Artifact(ctx, m.mrq, path, formats.Digests{}, out); err != nil {
		w.Header().Del(resolvedFromHeader)
		return err
	}
	rq.Host.Resolver().Resolved(rq, source)
	if rq.Method == http.MethodHead && rq.Route.Name == routeChartGet {
		m.mrq.Host.Remote().Probed(ctx, m.mrq, formats.Probe{Name: a.name, Version: canonical(a.version), Files: []formats.Path{path}})
	}
	return nil
}
