package cran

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
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a client reads of a virtual repository (R-CRAN-020): an index and Meta/archive.rds merged at the request from the members' parts,
// kept in the replica's rendition cache under the members' states (Q-CRAN-28), and a package file from the member whose index lists its
// name. Every request passes the read of the virtual repository's path first (R-AUTHZ-009 rule 1).
//
//	plan (members the caller reads, their fill right) ─▶ per member its state: a local's directory revision; a remote's stored index (and
//	archive.rds), fetched or revalidated for a caller who may fill it, its cache view for another, and the revision of what it stores
//	─▶ key: the members, their states, fill rights, settings, delivery rules; the endpoint and its exposure
//	   ─▶ of a caller whose read narrows names, its reads of the members (vreads)
//	─▶ kept and its claim decisions unchanged: served; else merged and kept, unless a member was left out or a read has no read set
//	   (rendered for that caller at the request)

// The Cache-Status of a merge a member was left out of (R-REPO-020): it is never kept.
const statusPartial = "quader; detail=partial"

// resolvedFromHeader names the member that served a package file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// virtualRenderVersion is part of a kept merge's key: a change of what the merge writes raises it.
const virtualRenderVersion = 2

// vmember is one member of a virtual repository's request.
type vmember struct {
	pm formats.PlannedMember
	// mrq is the member's request; for a remote member the caller may not fill, its cache view, which never contacts the upstream and
	// never refuses (R-AUTHZ-008).
	mrq *formats.Request
	// view is the member's request's view of its documents, the remote's readers' (servedIndex, joinedArchive); files is the same view
	// over a list's files (fileView, R-CRAN-026), as a local's own lists and files read it.
	view  formats.ExposureView
	files fileView
	// failure is what left a remote member out (R-REPO-020): it brings no part, and the merge is partial and kept for no one.
	failure error
	// state names what the member's parts are read from, for the kept merge's key; changed is the newest time of it.
	state   []string
	changed time.Time
	// x and arch are a remote member's stored upstream index of the directory and archive.rds, nil where none is stored.
	x    *upstreamIndex
	arch *upstreamArchive
}

func (m *vmember) local() bool { return m.pm.Tier == formats.TierLocal }

// restricted reports a remote member the caller may not fill: its part is what it stores.
func (m *vmember) restricted() bool { return !m.local() && !m.pm.MayFill }

// absent reports a member left out of the merge for a failure of its upstream (R-REPO-020).
func (m *vmember) absent() bool { return m.failure != nil }

// directory reads the member's files of a contrib directory that its request's view admits (R-EP-018, R-CUR-003), as Store.Directory
// through the view a local's own lists read (fileView.directory).
func (m *vmember) directory(ctx context.Context, st Store, dir string) func(begin func(rows.Revision) error, file func(*rows.File) error) error {
	return m.files.directory(func(begin func(rows.Revision) error, file func(*rows.File) error) error {
		return st.Directory(ctx, m.pm.Member.ID, dir, begin, file)
	})
}

// vmerge is one request's merge of a list of a virtual repository.
type vmerge struct {
	f    *Format
	rq   *formats.Request
	st   Store
	plan *formats.VirtualPlan
	ms   []*vmember
	// decisions are the answers of the claims, pin rules and patterns about each name in each member, in the order the merge asked them;
	// a kept merge is served only while every answer is the same, since a claim set by hand changes no member's state.
	decisions []decision
	asked     map[decisionKey]bool
	askErr    error
}

type decision struct {
	member int
	name   string
	away   bool
}

type decisionKey struct {
	member int
	name   string
}

// newMerge plans the request's members (R-REPO-019 steps 1 to 5) for the path, local before remote and each in its position. The plan
// decides each member's read and fill anywhere in it (PathInfo.NameFiltered), and the members' requests fetch so
// (formats.Request.WithRepositoryFill): a caller whose grants name packages is shown each member's names as that member would show them.
func (f *Format) newMerge(ctx context.Context, rq *formats.Request, p formats.Path) (*vmerge, error) {
	rq = rq.WithRepositoryFill()
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil {
		return nil, err
	}
	vm := &vmerge{f: f, rq: rq, st: st, plan: plan, asked: map[decisionKey]bool{}}
	if !plan.Admitted {
		return vm, nil
	}
	vm.ms, err = members(rq, plan)
	return vm, err
}

// members are the plan's members in the resolution order with their requests: a remote member the caller may not fill is read through
// its cache view.
func members(rq *formats.Request, plan *formats.VirtualPlan) ([]*vmember, error) {
	pms := slices.Clone(plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	out := make([]*vmember, 0, len(pms))
	for _, pm := range pms {
		mrq, ok, err := memberRequest(rq, pm.Member.Name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		m := &vmember{pm: pm, mrq: mrq, view: formats.DocumentView(mrq), files: filesView(mrq)}
		if m.restricted() {
			cv := *mrq
			cv.CacheView = true
			m.mrq = &cv
		}
		out = append(out, m)
	}
	return out, nil
}

// read reads each member's state of the directory, and of archive.rds where archive is set: a local's revision; a remote's stored
// documents through its engine and the revision of what it stores. A remote member that cannot be asked is left out with the failure.
func (vm *vmerge) read(ctx context.Context, dir contribDir, archive bool) error {
	for _, m := range vm.ms {
		if m.local() {
			rev, err := vm.st.Revision(ctx, m.pm.Member.ID, dir.String())
			if err != nil {
				return err
			}
			m.state, m.changed = []string{strconv.FormatInt(rev.Revision, 10)}, rev.ChangedAt
			continue
		}
		if err := vm.readRemote(ctx, m, dir, archive); err != nil {
			if !leftOut(ctx, m, err) {
				return err
			}
			m.failure, m.x, m.arch = err, nil, nil
		}
	}
	return nil
}

// readRemote reads a remote member's stored documents and the revision of what it stores of the directory.
func (vm *vmerge) readRemote(ctx context.Context, m *vmember, dir contribDir, archive bool) error {
	x, doc, err := vm.f.upstreamIndexOf(ctx, m.mrq, dir)
	if err = noneStored(err); err != nil {
		return err
	}
	m.x, m.state = x, []string{"index " + docDigest(doc)}
	if doc != nil && !absentDoc(doc) {
		m.changed = doc.FetchedAt
	}
	if archive {
		a, adoc, err := vm.f.upstreamArchiveOf(ctx, m.mrq)
		if err = noneStored(err); err != nil {
			return err
		}
		m.arch, m.state = a, append(m.state, "archive "+docDigest(adoc))
		if adoc != nil && !absentDoc(adoc) && adoc.FetchedAt.After(m.changed) {
			m.changed = adoc.FetchedAt
		}
	}
	rev, err := vm.st.Revision(ctx, m.pm.Member.ID, dir.String())
	if err != nil {
		return err
	}
	m.state = append(m.state, "stored "+strconv.FormatInt(rev.Revision, 10))
	if rev.ChangedAt.After(m.changed) {
		m.changed = rev.ChangedAt
	}
	return nil
}

// noneStored is err, except a cache view's 404 of a document the remote never stored: the member then lists what it stores alone.
func noneStored(err error) error {
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return nil
	}
	return err
}

// leftOut reports whether a remote member is left out of the merge for err: its upstream failed or its document cannot be read
// (R-REPO-020). A local member's error and a cancelled request fail the request.
func leftOut(ctx context.Context, m *vmember, err error) bool {
	return !m.local() && ctx.Err() == nil && errs.IsMemberFailure(err)
}

// failed is the first failure when every member was left out: the answer of R-REPO-019 step 7. Nil when one member was read, or none
// takes part, which is the empty list of a directory no member serves (Q-CRAN-10).
func (vm *vmerge) failed() error {
	var first error
	for _, m := range vm.ms {
		if m.failure == nil {
			return nil
		}
		first = cmp.Or(first, m.failure)
	}
	return first
}

func (vm *vmerge) partial() bool {
	return slices.ContainsFunc(vm.ms, func(m *vmember) bool { return m.failure != nil })
}

// whole reports a merge no member is missing from and none of whose parts is cut to what its remote stores.
func (vm *vmerge) whole() bool {
	return !vm.partial() && !slices.ContainsFunc(vm.ms, (*vmember).restricted)
}

// changed is the newest time of the members' states: a kept list's Last-Modified.
func (vm *vmerge) changed() time.Time {
	var t time.Time
	for _, m := range vm.ms {
		if m.changed.After(t) {
			t = m.changed
		}
	}
	return t
}

// key is the kept merge's key: the virtual repository, its settings, the path, and of each member in the resolution order its id, tier,
// fill right, settings, delivery rules and state; the endpoint and its exposure fingerprint, whose view the parts are read through.
func (vm *vmerge) key(path string) formats.RenditionKey {
	h := sha256.New()
	field := func(s string) {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	for _, m := range vm.ms {
		field(strconv.FormatInt(m.pm.Member.ID, 10) + "/" + strconv.Itoa(int(m.pm.Tier)) + "/" + strconv.FormatBool(m.pm.MayFill) + "/" +
			strconv.FormatInt(m.mrq.Repo.Serving, 10) + "/" + formats.Delivery(m.mrq).Fingerprint())
		field(strings.Join(m.state, " "))
	}
	return formats.RenditionKey{
		Repo: vm.rq.RepoRef(), Variant: "virtual@" + path + "@" + hex.EncodeToString(h.Sum(nil)), Encoding: "identity",
		Endpoint: vm.rq.Endpoint.Name, Exposure: vm.rq.Endpoint.ExposureFingerprint, Settings: strconv.FormatInt(vm.rq.Repo.Serving, 10),
		RenderVersion: virtualRenderVersion,
	}
}

// away asks once per name and member whether the claims, pin rules or patterns keep the name from the member at place i, and records
// the answer; an error is kept for the merge to return.
func (vm *vmerge) away(ctx context.Context, i int, name string) bool {
	k := decisionKey{member: i, name: name}
	if a, ok := vm.asked[k]; ok {
		return a
	}
	a, err := searchguard.KeepsPackage(ctx, vm.rq, vm.ms[i].pm.Member, name)
	if err != nil {
		vm.askErr = cmp.Or(vm.askErr, err)
		return true
	}
	vm.asked[k] = a
	vm.decisions = append(vm.decisions, decision{member: i, name: name, away: a})
	return a
}

// vreads is what the caller reads of the merge's members, each in its place (R-AUTHZ-009 rule 2, Q-CRAN-82): the one value a merge is
// filtered by and its key is made from.
type vreads struct {
	members []memberRead
	// seal is the read scope's: what the members' marks stand in a key as (Q-ARCH-88660).
	seal func(text string) (string, bool)
}

// memberRead is what the caller reads of one member.
type memberRead struct {
	names nameFilter // nil: every name
	// mark is the read in a key: "*" for the member read whole, "-" for nothing of it, else its read set's fingerprint; nil where the
	// caller's read scope states no read set. It is asked for a kept merge alone (R-BAS-081).
	mark func() string
}

// reads is the caller's read of the members, decided by the name as each member's own lists decide it (listView).
func (vm *vmerge) reads(ctx context.Context) (vreads, error) {
	names := make([]qname.Repo, len(vm.ms))
	for i, m := range vm.ms {
		names[i] = m.pm.Member.Name
	}
	scope, err := vm.rq.Host.Resolver().ReadScope(ctx, vm.rq, names)
	if err != nil {
		return vreads{}, err
	}
	is := func(mark string) func() string { return func() string { return mark } }
	out := make([]memberRead, len(vm.ms))
	for i, n := range names {
		switch scope.Shape(n) {
		case formats.ReadAll:
			out[i].mark = is("*")
		case formats.ReadRows:
			v := readsOf(scope, n)
			out[i].names = v.reads
			if v.set != nil {
				out[i].mark = v.set.Fingerprint
			}
		default:
			out[i] = memberRead{names: func(string) bool { return false }, mark: is("-")}
		}
	}
	return vreads{members: out, seal: scope.Seal}, nil
}

// show is how the members' names are shown to the caller: nil for a caller who reads every member whole; else, per member, a name passes
// when the caller may read it there. It runs after the choice, so a name the caller may not read in the member it is taken from is
// absent, never taken from a later member.
func (r vreads) show() func(member int, name string) bool {
	if !slices.ContainsFunc(r.members, func(m memberRead) bool { return m.names != nil }) {
		return nil
	}
	return func(i int, name string) bool { return r.members[i].names == nil || r.members[i].names(name) }
}

// keptKey is k as the key the merge is kept under for the callers with the same reads of the members: k itself for a caller who reads
// every member whole, else with the reads' marks, sealed by the host. ok is false for a merge kept for no one: a member was left out, a
// read has no read set, or the host seals nothing.
func (vm *vmerge) keptKey(k formats.RenditionKey, r vreads) (key formats.RenditionKey, ok bool) {
	switch {
	case vm.partial() || slices.ContainsFunc(r.members, func(m memberRead) bool { return m.mark == nil }):
		return k, false
	case r.show() == nil:
		return k, true
	}
	h := sha256.New()
	for i, m := range r.members {
		_, _ = io.WriteString(h, strconv.FormatInt(vm.ms[i].pm.Member.ID, 10)+" "+m.mark()+"\n")
	}
	k.ReadSet, ok = r.seal(hex.EncodeToString(h.Sum(nil)))
	return k, ok
}

// indexPart reads a member's part of a contrib directory (nil for a member left out): a local's newest file of each name; a remote's served
// index, or what it stores for a caller who may not fill it.
func (vm *vmerge) indexPart(ctx context.Context, m *vmember, dir contribDir) (*vpart, error) {
	if m.absent() {
		return nil, nil
	}
	if m.local() {
		x, _, err := renderIndex(dir, m.directory(ctx, vm.st, dir.String()), nil)
		if err != nil {
			return nil, err
		}
		return partOf(x, dir.binary()), nil
	}
	x := m.x
	if x == nil {
		x = &upstreamIndex{dir: dir, files: map[string]int{}}
	}
	if m.restricted() {
		stored, err := storedFiles(m.directory(ctx, vm.st, dir.String()), nil)
		if err != nil {
			return nil, err
		}
		ix, err := storedIndex(x, stored, m.view)
		if err != nil {
			return nil, err
		}
		return partOf(ix, dir.binary()), nil
	}
	held, err := heldFiles(ctx, vm.st, m.pm.Member.ID, x, nil, m.view)
	if err != nil {
		return nil, err
	}
	ix, err := servedIndex(x, nil, m.view, held)
	if err != nil {
		return nil, err
	}
	return partOf(ix, dir.binary()), nil
}

// archivePart reads a member's archive.rds (nil for a member left out): a local's from its rows (R-CRAN-009); a remote's joined with what
// it stores (R-CRAN-018), or what it stores alone for a caller who may not fill it. held is charged for a remote's part with its place in
// the list written of it.
func (vm *vmerge) archivePart(ctx context.Context, held *workmem.Meter, m *vmember) (varchive, error) {
	if m.absent() {
		return nil, nil
	}
	if m.local() {
		a, _, err := renderArchive(m.directory(ctx, vm.st, dirSources), nil)
		return archiveOf(a), err
	}
	stored, files, err := filesByName(m.directory(ctx, vm.st, dirSources))
	if err != nil {
		return nil, err
	}
	if m.restricted() {
		return archiveOf(joinedArchive(nil, nil, stored, nil, m.view)), nil
	}
	if m.arch != nil {
		files += m.arch.files
	}
	if err := held.Add(int64(files) * 256); err != nil {
		return nil, err
	}
	return archiveOf(joinedArchive(m.arch, m.x, stored, nil, m.view)), nil
}

// partEntryBytes is what an entry of a member's part takes in the part, the choice and the merged index beside its record.
const partEntryBytes = 256

// indexParts reads every member's part of the directory and charges each to held: its entries, and of a local member also their records,
// which a remote shares with its parsed index.
func (vm *vmerge) indexParts(ctx context.Context, held *workmem.Meter, dir contribDir) ([]*vpart, error) {
	parts := make([]*vpart, len(vm.ms))
	for i, m := range vm.ms {
		p, err := vm.indexPart(ctx, m, dir)
		if err != nil {
			return nil, err
		}
		if err := held.Add(p.bytes(m.local())); err != nil {
			return nil, err
		}
		parts[i] = p
	}
	return parts, nil
}

// renderIndexForm merges the members' parts of the directory and renders one form of the index.
func (vm *vmerge) renderIndexForm(ctx context.Context, dir contribDir, file string, show func(int, string) bool) ([]byte, error) {
	held := workmem.NewMeter(ctx, chargeStep)
	defer held.Release()
	parts, err := vm.indexParts(ctx, held, dir)
	if err != nil {
		return nil, err
	}
	picks := choose(parts, func(i int, n string) bool { return vm.away(ctx, i, n) })
	if vm.askErr != nil {
		return nil, vm.askErr
	}
	return mergedIndex(parts, picks, show, dir).form(ctx, file)
}

// renderArchiveRDS merges the members' archive.rds by the choice of the source index and writes it (R-CRAN-009's writer).
func (vm *vmerge) renderArchiveRDS(ctx context.Context, show func(int, string) bool) ([]byte, error) {
	src := contribDir{kind: dirSource}
	held := workmem.NewMeter(ctx, chargeStep)
	defer held.Release()
	parts, err := vm.indexParts(ctx, held, src)
	if err != nil {
		return nil, err
	}
	away := func(i int, n string) bool { return vm.away(ctx, i, n) }
	picks := choose(parts, away)
	archives := make([]varchive, len(vm.ms))
	for i, m := range vm.ms {
		if archives[i], err = vm.archivePart(ctx, held, m); err != nil {
			return nil, err
		}
	}
	a := mergedArchive(archives, picks, away, show)
	if vm.askErr != nil {
		return nil, vm.askErr
	}
	v, err := a.Value()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := rds.Write(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// handleVirtualList is GET and HEAD of a contrib directory's index and of src/contrib/Meta/archive.rds of a virtual repository
// (R-CRAN-020, Q-CRAN-28): the members' parts merged by name, kept for every caller with the same reads of the members (keptKey) with an ETag
// of the key and the body, since the key does not name the claims; else rendered at the request with the ETag of its bytes and without a
// Last-Modified: the members' times move with what the caller is not shown (R-EP-018).
func (f *Format) handleVirtualList(ctx context.Context, rq *formats.Request, w http.ResponseWriter, loc location, media string) error {
	path := loc.path()
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	vm, err := f.newMerge(ctx, rq, formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !vm.plan.Admitted {
		return vm.plan.Unknown(notServed(path))
	}
	archive := loc.kind == kindArchiveIndex
	if err := vm.read(ctx, loc.dir, archive); err != nil {
		return err
	}
	if err := vm.failed(); err != nil {
		return err
	}
	reads, err := vm.reads(ctx)
	if err != nil {
		return err
	}
	show := reads.show()
	render := func(ctx context.Context) ([]byte, error) {
		if archive {
			return vm.renderArchiveRDS(ctx, show)
		}
		return vm.renderIndexForm(ctx, loc.dir, loc.file, show)
	}
	var (
		body    []byte
		etag    string
		changed time.Time
	)
	if key, ok := vm.keptKey(vm.key(path), reads); ok {
		var sum [32]byte
		body, sum, err = vm.kept(ctx, key, render)
		etag, changed = keyETag(key, sum[:]), vm.changed()
	} else {
		body, err = render(ctx)
		etag = contentETag(sha256.Sum256(body))
	}
	if err != nil {
		return err
	}
	if vm.partial() {
		w.Header().Set("Cache-Status", statusPartial)
	}
	return answerList(w, rq, media, cacheControl(ctx, rq, vm.whole()), body, etag, changed)
}

// kept is the list under key (Q-CRAN-84): the kept one while its claim decisions are this request's answers still, else rendered and kept,
// once for the requests that ask it meanwhile. The members' documents were read by each request before (read). sum is the body's SHA-256.
func (vm *vmerge) kept(ctx context.Context, key formats.RenditionKey, render func(context.Context) ([]byte, error)) (body []byte, sum [32]byte, err error) {
	cache, mine := vm.rq.Host.Renditions(), false
	merge := func(ctx context.Context) ([]byte, error) {
		b, err := render(ctx)
		if err != nil {
			return nil, err
		}
		body, sum, mine = b, sha256.Sum256(b), true
		return vm.pack(sum, body), nil
	}
	packed, err := cache.Load(ctx, key, merge)
	if err != nil || mine {
		return body, sum, err
	}
	if b, s, ok, err := vm.unpack(ctx, packed); err != nil || ok {
		return b, s, err
	}
	if packed, err = merge(ctx); err != nil {
		return nil, sum, err
	}
	cache.Put(key, packed)
	return body, sum, nil
}

// pack is a merge as the rendition cache keeps it: the body's SHA-256, the decisions' length in decimal and a newline, their lines
// "<member> <0|1> <name>", then the body.
func (vm *vmerge) pack(sum [32]byte, body []byte) []byte {
	var d strings.Builder
	for _, x := range vm.decisions {
		bit := "0"
		if x.away {
			bit = "1"
		}
		d.WriteString(strconv.Itoa(x.member) + " " + bit + " " + x.name + "\n")
	}
	n := strconv.Itoa(d.Len()) + "\n"
	out := make([]byte, 0, len(sum)+len(n)+d.Len()+len(body))
	out = append(out, sum[:]...)
	out = append(out, n...)
	out = append(out, d.String()...)
	return append(out, body...)
}

// unpack reads a kept merge; ok is false when one of its decisions is no longer the answer of the claims, pin rules and patterns, or the
// entry does not read, and the merge is made again.
func (vm *vmerge) unpack(ctx context.Context, kept []byte) (body []byte, sum [32]byte, ok bool, err error) {
	if len(kept) < len(sum) {
		return nil, sum, false, nil
	}
	copy(sum[:], kept)
	rest := kept[len(sum):]
	k := bytes.IndexByte(rest, '\n')
	n, nerr := strconv.Atoi(string(rest[:max(k, 0)]))
	if k < 0 || nerr != nil || n < 0 || n > len(rest)-k-1 {
		return nil, sum, false, nil
	}
	lines, body := string(rest[k+1:k+1+n]), rest[k+1+n:]
	for line := range strings.Lines(lines) {
		i, tail, ok1 := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		bit, name, ok2 := strings.Cut(tail, " ")
		at, aerr := strconv.Atoi(i)
		if !ok1 || !ok2 || aerr != nil || at < 0 || at >= len(vm.ms) {
			return nil, sum, false, nil
		}
		away, err := searchguard.KeepsPackage(ctx, vm.rq, vm.ms[at].pm.Member, name)
		if err != nil || away != (bit == "1") {
			return nil, sum, false, err
		}
	}
	return body, sum, true, nil
}
