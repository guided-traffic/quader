package rubygems

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The built index (formats/rubygems.md R-GEMS-020, Q-GEMS-24). versions, names and the three specs files of a virtual repository, and of
// a remote with delivery rules, are the size of an upstream's (25 MB of versions on rubygems.org), which no request renders: the job
// rubygems-index builds them and stores them as blobs, and a request serves the stored build (handlers_built.go).
//
//	run    ─▶ the members' states: a local's listed files, a remote's stored versions and the files it holds ─▶ fingerprint
//	       ─▶ the build of the same state: nothing to do │ built less than rubygems.virtual_index_interval ago: asked for again later
//	       ─▶ what changed: a local's names whole, what each remote member appended to its versions since the last run (its cursor),
//	          the names whose member lost them, read from the members whole
//	       ─▶ per changed name the first member that holds it and is not kept away from it (R-GEMS-019), its lines under its rules
//	       ─▶ versions: a line appended per name whose served lines changed, written anew on the first run of a month;
//	          names, the specs files and the state of each name written anew
//
// A name's served lines carry its member's MD5: a local's info MD5, a remote's upstream MD5 while the remote serves its stored info
// unchanged, and zeroMD5 where the remote appends held lines or its rules remove lines, an MD5 no info file has (Q-GEMS-25).

// buildRenderVersion is part of a build's configuration: a change of what a build writes raises it, and the next run builds every name.
const buildRenderVersion = 5

// zeroMD5 is the MD5 of a name whose served info differs from its member's upstream file (Q-GEMS-25): no file has it, so Bundler asks the
// info on every run and gets 304 from its ETag.
const zeroMD5 = "00000000000000000000000000000000"

// maxVersionsEntries is how many version entries of one remote member's versions a build reads (Q-GEMS-57): 2.6 times what rubygems.org's
// file lists (1,892,904 on 2026-12-23), the margin MaxDocumentBytes has over its bytes. A variable so that a unit test passes it with a
// few.
var maxVersionsEntries = 5_000_000

// cursorLast is how much of the last line before a cursor's offset it keeps to find it there again.
const cursorLast = 256

// BuildSource is what the job reads of the repository model (the composition root's routing): the repository a build is for, from
// stored configuration, never a caller's.
type BuildSource interface {
	// BuildRepository is the repository of the id as its build sees it; ok is false for an id that names no RubyGems repository.
	BuildRepository(ctx context.Context, repoID int64) (r BuildRepo, ok bool, err error)
}

// BuildRepo is a repository a build is for, as BuildRepoOf reads it.
type BuildRepo struct {
	Ref     formats.RepoRef
	Version int64
	// Rules are a remote repository's delivery rules, nil for none.
	Rules *rules.Set
	// Members are the members the build reads (buildMembers).
	Members []BuildMember
	// KeepsPackage is repository.Routing.KeepsPackage of a virtual repository: whether its claims, pin rules and patterns or the member's
	// delivery rules keep the package of exactly this name from a member.
	KeepsPackage func(ctx context.Context, member formats.RepoRef, name string) (bool, error)
}

// BuildRepoOf is the repository a request addresses as its build reads it; the job's source reads it the same way, from a request of
// the repository alone. KeepsPackage is the caller's to set.
func BuildRepoOf(rq *formats.Request) BuildRepo {
	return BuildRepo{Ref: rq.RepoRef(), Version: rq.Repo.Version, Rules: rq.Repo.Delivery(), Members: buildMembers(rq)}
}

// serves reports whether the repository serves a build: a virtual repository and a remote with delivery rules.
func (b BuildRepo) serves() bool {
	return b.Ref.Class == formats.Virtual || (b.Ref.Class == formats.Remote && b.Rules != nil)
}

// BuildMember is a member of a build: a virtual repository's member, or a remote with rules that is its own build's one member.
type BuildMember struct {
	Ref     formats.RepoRef
	Version int64
	// Rules are a remote member's delivery rules, nil for none.
	Rules *rules.Set
}

func (m BuildMember) local() bool { return m.Ref.Class == formats.Local }

// buildMembers are the members a repository's build reads (R-GEMS-019, R-GEMS-020): a virtual repository's own local and remote members
// that are switched on and active, local before remote, each in its place; a remote with delivery rules alone; none for any other.
func buildMembers(rq *formats.Request) []BuildMember {
	r := rq.Repo
	switch {
	case r.Class == formats.Remote && r.Delivery() != nil:
		return []BuildMember{{Ref: rq.RepoRef(), Version: r.Version, Rules: r.Delivery()}}
	case r.Class != formats.Virtual:
		return nil
	}
	var out []BuildMember
	for _, m := range r.Members() {
		if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
			continue
		}
		ref := formats.RepoRef{ID: m.NumericID(), Name: m.Name, Class: m.Class, Format: formats.ID(m.Format)}
		out = append(out, BuildMember{Ref: ref, Version: m.Version, Rules: m.Delivery()})
	}
	slices.SortStableFunc(out, func(a, b BuildMember) int {
		switch {
		case a.local() == b.local():
			return 0
		case a.local():
			return -1
		}
		return 1
	})
	return out
}

// builds reports whether the repository a request addresses serves a build: a virtual repository and a remote with delivery rules.
func builds(rq *formats.Request) bool {
	return rq.Repo.Class == formats.Virtual || (rq.Repo.Class == formats.Remote && rq.Repo.Delivery() != nil)
}

// mstate is a member's stored state as a build reads it: a local's listed files; a remote's stored versions and the files it holds.
type mstate struct {
	m           BuildMember
	listed      []rows.Listed
	versions    rows.Blob
	hasVersions bool
}

// readStates reads the members' stored states.
func readStates(ctx context.Context, st Store, ms []BuildMember) ([]mstate, error) {
	out := make([]mstate, len(ms))
	for i, m := range ms {
		out[i].m = m
		ls, err := st.Listed(ctx, m.Ref.ID)
		if err != nil {
			return nil, err
		}
		out[i].listed = ls
		if m.local() {
			continue
		}
		if out[i].versions, out[i].hasVersions, err = st.StoredBlob(ctx, m.Ref.ID, pathVersions); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// fingerprint names the state a build is made from: cfg the repository, its settings and rules, the claims of the format and each
// member's id, settings and rules in the resolution order; fp cfg and each member's stored state. A build is current while fp is the same,
// and a run reads the members whole when cfg changed.
func fingerprint(r BuildRepo, claims string, ms []mstate) (fp, cfg string) {
	h := sha256.New()
	put := func(ss ...string) {
		for _, s := range ss {
			_, _ = io.WriteString(h, s)
			_, _ = h.Write([]byte{0})
		}
	}
	put(strconv.Itoa(buildRenderVersion), strconv.FormatInt(r.Ref.ID, 10), string(r.Ref.Class), strconv.FormatInt(r.Version, 10), claims)
	for _, s := range ms {
		put(strconv.FormatInt(s.m.Ref.ID, 10), string(s.m.Ref.Class), strconv.FormatInt(s.m.Version, 10), s.m.Rules.Fingerprint())
	}
	cfg = hex.EncodeToString(h.Sum(nil))
	h.Reset()
	put(cfg)
	for _, s := range ms {
		for _, l := range s.listed {
			put(l.Name, l.InfoMD5, l.Version, l.Platform)
		}
		put("|", strconv.FormatBool(s.hasVersions), hex.EncodeToString(s.versions.SHA256[:]), strconv.FormatInt(s.versions.Size, 10))
	}
	return hex.EncodeToString(h.Sum(nil)), cfg
}

// RunIndex is the job rubygems-index of a repository at the time now (R-GEMS-020): the build of a virtual repository's or a filtered
// remote's index, unless it is current; a build less than interval after the last is asked for again after the rest of the interval.
// whole is a reindex's (R-REPO-016): the build is written anew whether current or not, as if none were stored, every name from its first
// member, each remote member read whole and its cursor set anew, versions with the time of this run.
func RunIndex(ctx context.Context, st Store, src BuildSource, repoID int64, whole bool, interval time.Duration, now time.Time) error {
	r, ok, err := src.BuildRepository(ctx, repoID)
	if err != nil || !ok || !r.serves() {
		return err
	}
	ms := r.Members
	claims, err := st.ClaimsFingerprint(ctx)
	if err != nil {
		return err
	}
	states, err := readStates(ctx, st, ms)
	if err != nil {
		return err
	}
	fp, cfg := fingerprint(r, claims, states)
	old, found, err := st.Build(ctx, repoID)
	switch {
	case err != nil:
		return err
	case whole || !found || !old.Built():
		old = rows.Build{}
	case old.Fingerprint == fp:
		return nil
	case now.Sub(old.BuiltAt) < interval:
		return st.RequestBuild(ctx, repoID)
	}
	b := &builder{st: st, repo: r.Ref, keepsPackage: r.KeepsPackage, ms: states, old: old, cfg: cfg, now: now.UTC()}
	nb, files, err := b.run(ctx)
	if err != nil {
		return failBuild(ctx, st, repoID, fp, err)
	}
	nb.RepoID, nb.Fingerprint, nb.Config = repoID, fp, cfg
	if err := st.PutBuild(ctx, nb, files); err != nil {
		return failBuild(ctx, st, repoID, fp, err)
	}
	return nil
}

// failBuild records that the build of a state failed, so that a request for the same state answers at once; the old build stays served.
// The error is returned, and the job tries again.
func failBuild(ctx context.Context, st Store, repoID int64, fp string, err error) error {
	if ctx.Err() != nil {
		return err
	}
	reason := "The index could not be built."
	if e, ok := errs.As(err); ok && e.Detail != "" {
		reason = e.Detail
	}
	return errors.Join(err, st.FailBuild(ctx, repoID, fp, reason))
}

// servedName is what the build serves of a name: the member it comes from, the member's own lines (raw, before its rules) and the lines
// served, each with its MD5.
type servedName struct {
	member  int64
	raw     []index.Entry
	rawMD5  string
	entries []index.Entry
	md5     string
}

// remoteRead is what a run read of a remote member's stored versions: every name, where it read the file whole, or the lines appended
// since its cursor by name; and the cursor of the next run.
type remoteRead struct {
	whole  bool
	all    map[string]index.GemState
	tail   map[string][]index.VersionsLine
	cursor rows.Cursor
}

// builder is one run of a build.
type builder struct {
	st           Store
	repo         formats.RepoRef
	keepsPackage func(ctx context.Context, member formats.RepoRef, name string) (bool, error)
	ms           []mstate
	old          rows.Build
	cfg          string
	now          time.Time

	pos     map[int64]int
	locals  map[int64]map[string]index.GemState
	held    map[int64]map[string][]index.Entry
	remotes map[int64]*remoteRead
	// before is the old build's state; prev is it where the configuration is the same, the state a run reads only the changes against.
	before, prev map[string]*servedName
}

// run builds the new state and the files that changed: versions appended or written anew, names, the specs files and the state.
func (b *builder) run(ctx context.Context) (rows.Build, map[string]io.Reader, error) {
	if err := b.readState(ctx); err != nil {
		return rows.Build{}, nil, err
	}
	full := !b.old.Built() || b.old.Config != b.cfg
	if !full {
		b.prev = b.before
	}
	b.pos = map[int64]int{}
	b.locals, b.held, b.remotes = map[int64]map[string]index.GemState{}, map[int64]map[string][]index.Entry{}, map[int64]*remoteRead{}
	cand := map[string]bool{}
	for i, s := range b.ms {
		b.pos[s.m.Ref.ID] = i
		if s.m.local() {
			b.locals[s.m.Ref.ID] = localStates(s.listed)
			for n := range b.locals[s.m.Ref.ID] {
				cand[n] = true
			}
			continue
		}
		b.held[s.m.Ref.ID] = heldEntries(s.listed)
		for n := range b.held[s.m.Ref.ID] {
			cand[n] = true
		}
		rr, err := b.readRemote(ctx, s, full)
		if err != nil {
			return rows.Build{}, nil, err
		}
		b.remotes[s.m.Ref.ID] = rr
		for n := range rr.all {
			cand[n] = true
		}
		for n := range rr.tail {
			cand[n] = true
		}
		if rr.whole {
			for n, sv := range b.before {
				if sv.member == s.m.Ref.ID {
					cand[n] = true
				}
			}
		}
	}
	for n, sv := range b.before {
		if full || b.isLocal(sv.member) {
			cand[n] = true
		}
	}
	next := maps.Clone(b.before)
	if next == nil {
		next = map[string]*servedName{}
	}
	pending := slices.Sorted(maps.Keys(cand))
	for len(pending) > 0 {
		var later []string
		scan := map[int64]bool{}
		for _, n := range pending {
			if err := ctx.Err(); err != nil {
				return rows.Build{}, nil, err
			}
			sv, need, err := b.resolve(ctx, n)
			switch {
			case err != nil:
				return rows.Build{}, nil, err
			case need != 0:
				scan[need] = true
				later = append(later, n)
			case sv == nil:
				delete(next, n)
			default:
				next[n] = sv
			}
		}
		for id := range scan {
			if err := b.readWhole(ctx, id); err != nil {
				return rows.Build{}, nil, err
			}
		}
		pending = later
	}
	return b.files(ctx, next)
}

// isLocal reports whether a member id is a local member of the build.
func (b *builder) isLocal(id int64) bool {
	i, ok := b.pos[id]
	return ok && b.ms[i].m.local()
}

// resolve is the served lines of a name (R-GEMS-019): those of the first member in the resolution order that holds it and is not kept
// away from it, under that member's rules; nil for a name no member serves. need is a remote member whose lines of the name the run
// does not know (the name's member lost it and the run read only what this one appended): it is read whole and the name resolved again.
func (b *builder) resolve(ctx context.Context, name string) (sv *servedName, need int64, err error) {
	prev := b.prev[name]
	for i, s := range b.ms {
		m := s.m
		if b.keepsPackage != nil {
			away, err := b.keepsPackage(ctx, m.Ref, name)
			if err != nil {
				return nil, 0, err
			}
			if away {
				continue
			}
		}
		var raw *index.GemState
		if m.local() {
			if g, ok := b.locals[m.Ref.ID][name]; ok {
				raw = &g
			}
		} else {
			rr := b.remotes[m.Ref.ID]
			switch {
			case rr.whole:
				if g, ok := rr.all[name]; ok {
					raw = &g
				}
			case prev != nil && prev.member == m.Ref.ID:
				g := applyTail(name, prev.raw, prev.rawMD5, rr.tail[name])
				raw = &g
			case prev == nil || b.after(prev.member, i):
				// The member did not hold the name at the last run: what it appended since is all it holds.
				if ls := rr.tail[name]; len(ls) > 0 {
					g := applyTail(name, nil, "", ls)
					raw = &g
				}
			default:
				return nil, m.Ref.ID, nil
			}
		}
		if raw == nil || len(raw.Versions) == 0 {
			continue
		}
		if sv := serve(m, name, *raw, b.held[m.Ref.ID][name]); sv != nil {
			return sv, 0, nil
		}
	}
	return nil, 0, nil
}

// after reports whether the member id comes after the place i in the resolution order.
func (b *builder) after(id int64, i int) bool {
	at, ok := b.pos[id]
	return !ok || at > i
}

// serve is what a member's lines of a name serve (R-GEMS-020): the entries its rules deliver, nil when they deliver none; the member's
// MD5, or zeroMD5 where its served info differs from its member's (a rule removed a line, the remote holds files its upstream no longer
// lists, Q-GEMS-25).
func serve(m BuildMember, name string, raw index.GemState, held []index.Entry) *servedName {
	if m.Rules != nil && !m.Rules.Package(name).Delivered {
		return nil
	}
	sv := &servedName{member: m.Ref.ID, raw: raw.Versions, rawMD5: raw.MD5, md5: raw.MD5}
	for _, e := range raw.Versions {
		if m.Rules == nil || m.Rules.Decide(name, e.Version).Delivered {
			sv.entries = append(sv.entries, e)
		}
	}
	if len(sv.entries) == 0 {
		return nil
	}
	differs := len(sv.entries) < len(raw.Versions) || sv.md5 == ""
	if !differs && len(held) > 0 {
		listed := entrySet(raw.Versions)
		differs = slices.ContainsFunc(held, func(h index.Entry) bool { return !listed[h] })
	}
	if differs && !m.local() {
		sv.md5 = zeroMD5
	}
	return sv
}

// entrySet are entries as a set.
func entrySet(es []index.Entry) map[index.Entry]bool {
	out := make(map[index.Entry]bool, len(es))
	for _, e := range es {
		out[e] = true
	}
	return out
}

// applyTail adds a member's lines of a name to what it held: the folding a client does (index.Fold).
func applyTail(name string, have []index.Entry, md5 string, tail []index.VersionsLine) index.GemState {
	lines := make([]index.VersionsLine, 0, len(tail)+1)
	if len(have) > 0 {
		lines = append(lines, index.VersionsLine{Name: name, Versions: have, MD5: md5})
	}
	return index.Fold(name, append(lines, tail...))
}

// localStates are a local member's names with their entries in RubyGems' order and their info MD5s (R-GEMS-005).
func localStates(ls []rows.Listed) map[string]index.GemState {
	out := map[string]index.GemState{}
	for i := 0; i < len(ls); {
		j := i
		for j < len(ls) && ls[j].Fold == ls[i].Fold {
			j++
		}
		out[ls[i].Name] = index.GemState{Name: ls[i].Name, Versions: entries(ls[i:j]), MD5: ls[i].InfoMD5}
		i = j
	}
	return out
}

// heldEntries are the files a remote member holds by name, as entries of the versions file.
func heldEntries(ls []rows.Listed) map[string][]index.Entry {
	out := map[string][]index.Entry{}
	for _, l := range ls {
		out[l.Name] = append(out[l.Name], index.Entry{Version: l.Version, Platform: indexPlatform(l.Platform)})
	}
	return out
}

// readRemote reads a remote member's stored versions: from its cursor on where the file still begins with the cursor's header and holds
// its last line before the offset, whole otherwise, and whole for a run that reads every name (full). A remote that stored no versions
// holds no name.
func (b *builder) readRemote(ctx context.Context, s mstate, full bool) (*remoteRead, error) {
	rr := &remoteRead{}
	if !s.hasVersions {
		rr.whole, rr.all = true, map[string]index.GemState{}
		return rr, nil
	}
	if !full {
		if c, ok := b.cursorOf(s.m.Ref.ID); ok {
			holds, err := b.cursorHolds(ctx, s.versions, c)
			if err != nil {
				return nil, err
			}
			if holds {
				return rr, b.readTail(ctx, rr, s, c)
			}
		}
	}
	return rr, b.readAll(ctx, rr, s)
}

// readWhole reads a remote member's stored versions whole, after a run found a name it needs all its lines of.
func (b *builder) readWhole(ctx context.Context, id int64) error {
	s := b.ms[b.pos[id]]
	rr := b.remotes[id]
	if rr.whole {
		return nil
	}
	rr.tail = nil
	return b.readAll(ctx, rr, s)
}

func (b *builder) cursorOf(id int64) (rows.Cursor, bool) {
	for _, c := range b.old.Cursors {
		if c.Member == id {
			return c, true
		}
	}
	return rows.Cursor{}, false
}

// cursorHolds reports whether a stored versions still begins with the cursor's header and holds its last line before its offset.
func (b *builder) cursorHolds(ctx context.Context, doc rows.Blob, c rows.Cursor) (bool, error) {
	last := int64(len(c.Last))
	if c.Header == "" || c.Offset > doc.Size || c.Offset < last || int64(len(c.Header))+1 > doc.Size {
		return false, nil
	}
	for _, part := range []struct {
		off  int64
		want string
	}{{0, c.Header + "\n"}, {c.Offset - last, c.Last}} {
		got, err := b.readRange(ctx, doc, part.off, int64(len(part.want)))
		if err != nil || string(got) != part.want {
			return false, err
		}
	}
	return true, nil
}

func (b *builder) readRange(ctx context.Context, doc rows.Blob, off, n int64) ([]byte, error) {
	rc, err := b.st.OpenBlob(ctx, doc, off, n)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, n))
}

// versionsTooLarge refuses a member's versions past what a build reads; the last build stays served.
func versionsTooLarge() error {
	return errs.E(errs.Unprocessable, errs.CodeContentRefused, "A member's versions is larger than the most a build reads.")
}

// readFrom reads a remote member's stored versions from an offset to its end.
func (b *builder) readFrom(ctx context.Context, doc rows.Blob, off int64) ([]byte, error) {
	if doc.Size-off > MaxDocumentBytes {
		return nil, versionsTooLarge()
	}
	return b.readRange(ctx, doc, off, doc.Size-off)
}

// readTail reads the lines a remote member appended after its cursor.
func (b *builder) readTail(ctx context.Context, rr *remoteRead, s mstate, c rows.Cursor) error {
	data, err := b.readFrom(ctx, s.versions, c.Offset)
	if err != nil {
		return err
	}
	end := bytes.LastIndexByte(data, '\n') + 1
	lines, entries, err := versionsLines(ctx, s.m, data[:end], c.Entries)
	if err != nil {
		return err
	}
	rr.tail, rr.cursor = lines, c
	if end > 0 {
		c.Offset, c.Entries = c.Offset+int64(end), entries
		rr.cursor = cursorAt(c, c.Last+string(data[:end]))
	}
	return nil
}

// readAll reads a remote member's stored versions whole: every name folded.
func (b *builder) readAll(ctx context.Context, rr *remoteRead, s mstate) error {
	data, err := b.readFrom(ctx, s.versions, 0)
	if err != nil {
		return err
	}
	header, _, _ := bytes.Cut(data, []byte("\n"))
	_, body, ok := bytes.Cut(data, []byte("\n"+index.Separator+"\n"))
	if !ok {
		body, ok = bytes.CutPrefix(data, []byte(index.Separator+"\n"))
	}
	rr.whole, rr.all = true, map[string]index.GemState{}
	if !ok {
		return nil
	}
	end := bytes.LastIndexByte(data, '\n') + 1
	body = body[:max(0, len(body)-(len(data)-end))]
	lines, entries, err := versionsLines(ctx, s.m, body, 0)
	if err != nil {
		return err
	}
	for n, ls := range lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		rr.all[n] = index.Fold(n, ls)
		delete(lines, n)
	}
	rr.cursor = cursorAt(rows.Cursor{Member: s.m.Ref.ID, Header: string(header), Offset: int64(end), Entries: entries}, string(data[:end]))
	return nil
}

// cursorAt is the cursor c with the last cursorLast bytes of the text before its offset.
func cursorAt(c rows.Cursor, before string) rows.Cursor {
	if len(before) > cursorLast {
		before = before[len(before)-cursorLast:]
	}
	c.Last = before
	return c
}

// versionsLines reads the lines of a member's versions by name, as Bundler does; a line it cannot read is left out, and one that is too
// long with a warning, since the gem then lacks versions. entries is how many version entries the file lists before body; the count with
// body's is returned and refused past maxVersionsEntries before a line's entries are read.
func versionsLines(ctx context.Context, m BuildMember, body []byte, entries int) (map[string][]index.VersionsLine, int, error) {
	out := map[string][]index.VersionsLine{}
	src := newUpstreamLines(bytes.NewReader(body))
	for {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		line, whole, err := src.next()
		switch {
		case errors.Is(err, io.EOF):
			return out, entries, nil
		case err != nil:
			return nil, 0, err
		case !whole:
			observability.LoggerFrom(ctx).Warn("a line of a member's versions is too long and is left out of the built index: the gem lacks its versions",
				"member", m.Ref.Name.String(), "gem", logName(lineName(line)), "max_bytes", upstreamLineBytes)
			continue
		case len(line) == 0:
			continue
		}
		if entries += bytes.Count(line, []byte(",")) + 1; entries > maxVersionsEntries {
			return nil, 0, versionsTooLarge()
		}
		if l, err := index.ParseVersionsLine(string(line)); err == nil {
			out[l.Name] = append(out[l.Name], l)
		}
	}
}

// readState reads the old build's state: what it served per name. A state whose content does not read is no old build: the run goes on as a
// reindex's does and writes every file anew (Q-GEMS-59).
func (b *builder) readState(ctx context.Context) error {
	blob, ok := b.old.Files[rows.BuildState]
	if !b.old.Built() || !ok {
		return nil
	}
	before, err := readServed(ctx, b.st, blob)
	if errors.Is(err, errStateDamaged) {
		observability.LoggerFrom(ctx).Warn("the state of a repository's built index does not read; the index is built anew",
			"repository", b.repo.Name.String(), "error", err)
		b.old = rows.Build{}
		return nil
	}
	b.before = before
	return err
}

// files writes the build's files from the state of every name: versions appended by the lines of the names whose served lines changed,
// or written anew on the first run of a month and on the first build; names, the specs files and the state anew when a name changed.
func (b *builder) files(ctx context.Context, next map[string]*servedName) (rows.Build, map[string]io.Reader, error) {
	nb := rows.Build{CreatedAt: b.old.CreatedAt}
	for _, s := range b.ms {
		nb.Members = append(nb.Members, s.m.Ref.ID)
		if rr, ok := b.remotes[s.m.Ref.ID]; ok && rr.cursor.Header != "" {
			nb.Cursors = append(nb.Cursors, rr.cursor)
		}
	}
	names := slices.Sorted(maps.Keys(next))
	files := map[string]io.Reader{}
	oldVersions, hasOld := b.old.Files[rows.BuildVersions]
	month := func(t time.Time) string { return t.UTC().Format("2006-01") }
	if !hasOld || !b.old.Built() || month(b.old.CreatedAt) != month(b.now) {
		nb.CreatedAt = b.now.Truncate(time.Second)
		doc := index.Versions{CreatedAt: nb.CreatedAt.Format(time.RFC3339)}
		for _, n := range names {
			doc.Lines = append(doc.Lines, linesOf(index.VersionsLine{Name: n, Versions: next[n].entries, MD5: next[n].md5})...)
		}
		files[rows.BuildVersions] = bytes.NewReader(doc.Render())
	} else {
		var tail bytes.Buffer
		changed := map[string]bool{}
		for n := range b.before {
			changed[n] = true
		}
		for n := range next {
			changed[n] = true
		}
		for _, n := range slices.Sorted(maps.Keys(changed)) {
			l, ok := appendLine(n, b.before[n], next[n])
			if !ok {
				continue
			}
			for _, l := range linesOf(l) {
				tail.WriteString(l.String())
				tail.WriteByte('\n')
			}
		}
		if tail.Len() > 0 {
			rc, err := b.st.OpenBlob(ctx, oldVersions, 0, oldVersions.Size)
			if err != nil {
				return rows.Build{}, nil, err
			}
			files[rows.BuildVersions] = &closingReader{Reader: io.MultiReader(rc, &tail), c: rc}
		}
	}
	if len(files) > 0 || !sameServed(b.before, next) {
		files[rows.BuildNames] = bytes.NewReader(index.RenderNames(names))
		listed := listedOfServed(names, next)
		for _, f := range []string{fileSpecs, fileLatestSpecs, filePrereleaseSpecs} {
			if err := ctx.Err(); err != nil {
				return rows.Build{}, nil, err
			}
			files[f] = bytes.NewReader(marshal.SpecsGz(specsTuples(f, listed)))
		}
		files[rows.BuildState] = bytes.NewReader(stateOf(names, next))
	}
	return nb, files, nil
}

// closingReader closes the reader it reads from once read to its end.
type closingReader struct {
	io.Reader
	c io.Closer
}

func (r *closingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		_ = r.c.Close()
	}
	return n, err
}

// appendLine is the line a run appends for a name whose served lines changed (R-GEMS-020): the removal of each entry no longer served,
// each entry new, and the new MD5; zeroMD5 for a name no member serves any more. A change of the MD5 alone lists the newest entry again,
// since a line without versions is no line a client reads. ok is false when nothing changed.
func appendLine(name string, old, now *servedName) (index.VersionsLine, bool) {
	var was, is []index.Entry
	oldMD5, md5 := "", zeroMD5
	if old != nil {
		was, oldMD5 = old.entries, old.md5
	}
	if now != nil {
		is, md5 = now.entries, now.md5
	}
	l := index.VersionsLine{Name: name, MD5: md5}
	if !slices.Equal(was, is) {
		served, had := entrySet(is), entrySet(was)
		for _, e := range was {
			if !served[e] {
				l.Versions = append(l.Versions, index.Entry{Version: e.Version, Platform: e.Platform, Removed: true})
			}
		}
		for _, e := range is {
			if !had[e] {
				l.Versions = append(l.Versions, e)
			}
		}
	}
	switch {
	case len(l.Versions) > 0:
		return l, true
	case md5 == oldMD5 || len(is) == 0:
		return index.VersionsLine{}, false
	}
	l.Versions = []index.Entry{is[len(is)-1]}
	return l, true
}

// sameServed reports whether two states serve the same lines.
func sameServed(a, b map[string]*servedName) bool {
	if len(a) != len(b) {
		return false
	}
	for n, x := range a {
		y, ok := b[n]
		if !ok || x.md5 != y.md5 || !slices.Equal(x.entries, y.entries) {
			return false
		}
	}
	return true
}

// listedOfServed names the served entries as the specs files list them: the platform as the entry names it, ruby for a pure gem.
func listedOfServed(names []string, next map[string]*servedName) []rows.Listed {
	count := 0
	for _, n := range names {
		count += len(next[n].entries)
	}
	out := make([]rows.Listed, 0, count)
	for _, n := range names {
		for _, e := range next[n].entries {
			v, err := gemver.Parse(e.Version)
			if err != nil {
				continue
			}
			p := e.Platform
			if p == "" {
				p = gemver.Ruby
			}
			out = append(out, rows.Listed{Name: n, Version: e.Version, Platform: p, Prerelease: v.Prerelease()})
		}
	}
	return out
}
