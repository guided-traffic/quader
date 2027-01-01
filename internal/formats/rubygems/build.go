package rubygems

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The built index (formats/rubygems.md R-GEMS-020, Q-GEMS-24). versions, names and the three specs files of a virtual repository, and of
// a remote with delivery rules, are the size of an upstream's (25 MB of versions on rubygems.org), which no request renders: the job
// rubygems-index builds them and stores them as blobs, and a request serves the stored build (handlers_built.go).
//
//	asked  ─▶ at once by a change of a member's gems, a settings change and the creation of the repository; after the rest of
//	          rubygems.virtual_index_interval by a read that finds the members moved on (Q-GEMS-19940, the data port's enqueue.go)
//	run    ─▶ a first build, a reindex or a changed configuration: a remote member that stored no versions yet is fetched (BuildRepo.Fetch)
//	       ─▶ the members' states: a local's listed files, a remote's stored versions and the files it holds ─▶ fingerprint
//	       ─▶ the build of the same state: nothing to do
//	       ─▶ a gem's change sooner after the last build than that one took: a run asked for then, and nothing else (Store.BuildPause)
//	       ─▶ what changed: a local's names whole, what each remote member appended to its versions since the last run (its cursor),
//	          the names whose member lost them, read from the members whole
//	       ─▶ per changed name the first member that holds it and is not kept away from it (R-GEMS-019), its lines under its rules
//	       ─▶ versions: a line appended per name whose served lines changed, written anew on the first run of a month;
//	          names, the specs files and the state of each name written anew
//	       ─▶ the member of each name whose member changed, which a virtual repository's info and files come from (owner), and the names
//	          nobody serves any more, whose info is the empty document while versions names them (handleInfoRoute)
//
// A name's served lines carry its member's MD5: a local's info MD5, a remote's upstream MD5 while the remote serves its stored info
// unchanged, and zeroMD5 where the remote appends held lines or its rules remove lines, an MD5 no info file has (Q-GEMS-25). The line that
// removes a name nobody serves any more carries emptyInfoMD5 (Q-GEMS-66970).

// buildRenderVersion is part of a build's configuration: a change of what a build writes, or of what its fingerprint takes, raises it, and
// the next run builds every name.
const buildRenderVersion = 7

// VersionsPath is the path of the compact index's versions, the document of a remote member a build reads (BuildRepo.Fetch).
const VersionsPath = pathVersions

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
	// CatchUp returns once the replica has applied every change of a repository and of a claim committed before the call:
	// BuildRepository and KeepsPackage answer from the replica's copies, which follow the stored state.
	CatchUp(ctx context.Context) error
}

// BuildRepo is a repository a build is for, as BuildRepoOf reads it.
type BuildRepo struct {
	Ref formats.RepoRef
	// Serving is the repository's serving version (R-REPO-011).
	Serving int64
	// Nested are the nested virtual repositories the members are reached through, each with its serving version: their patterns, pin rules
	// and switches decide the routing as well (R-REPO-018).
	Nested []string
	// ClaimRepos are the repositories whose claims of either scope decide which member a name comes from, beside the global claims of every
	// other (R-REPO-023): the repository, the nested ones and every member, one that is switched off too, whose claims stay in effect.
	ClaimRepos []int64
	// Rules are a remote repository's delivery rules, nil for none.
	Rules *rules.Set
	// Members are the members the build reads (buildMembers).
	Members []BuildMember
	// KeepsPackage is repository.Routing.KeepsPackage of a virtual repository: whether its claims, pin rules and patterns or the member's
	// delivery rules keep the package of exactly this name from a member.
	KeepsPackage func(ctx context.Context, member formats.RepoRef, name string) (bool, error)
	// Fetch brings the versions of a remote member up to date from its upstream as a background request; nil in a run that fetches
	// nothing.
	Fetch func(ctx context.Context, member formats.RepoRef) error
}

// BuildRepoOf is the repository a request addresses as its build reads it; the job's source reads it the same way, from a request of
// the repository alone. KeepsPackage and Fetch are the caller's to set.
func BuildRepoOf(rq *formats.Request) BuildRepo {
	b := BuildRepo{Ref: rq.RepoRef(), Serving: rq.Repo.Serving, Rules: rq.Repo.Delivery(), Members: buildMembers(rq)}
	b.ClaimRepos = append(b.ClaimRepos, b.Ref.ID)
	for _, n := range rq.Repo.Nested() {
		b.Nested = append(b.Nested, n.ID+":"+strconv.FormatInt(n.Serving, 10))
		b.ClaimRepos = append(b.ClaimRepos, n.NumericID())
	}
	for _, m := range rq.Repo.Members() {
		b.ClaimRepos = append(b.ClaimRepos, m.NumericID())
	}
	return b
}

// serves reports whether the repository serves a build: a virtual repository and a remote with delivery rules.
func (b BuildRepo) serves() bool {
	return b.Ref.Class == formats.Virtual || (b.Ref.Class == formats.Remote && b.Rules != nil)
}

// BuildMember is a member of a build: a virtual repository's member, or a remote with rules that is its own build's one member.
type BuildMember struct {
	Ref formats.RepoRef
	// Serving is the member's serving version (R-REPO-011).
	Serving int64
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
		return []BuildMember{{Ref: rq.RepoRef(), Serving: r.Serving, Rules: r.Delivery()}}
	case r.Class != formats.Virtual:
		return nil
	}
	var out []BuildMember
	for _, m := range r.Members() {
		if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
			continue
		}
		ref := formats.RepoRef{ID: m.NumericID(), Name: m.Name, Class: m.Class, Format: formats.ID(m.Format)}
		out = append(out, BuildMember{Ref: ref, Serving: m.Serving, Rules: m.Delivery()})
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

// readStates reads the members' stored states. A run gives mem, which charges the files of a member before they are read, for one
// statement a member; a request, which reads them each time, charges them once they are read.
func readStates(ctx context.Context, st Store, ms []BuildMember, mem *workmem.Meter) ([]mstate, error) {
	out := make([]mstate, len(ms))
	for i, m := range ms {
		out[i].m = m
		if mem != nil {
			files, texts, err := st.ListedSize(ctx, m.Ref.ID)
			if err != nil {
				return nil, err
			}
			if err := mem.Add(files*buildListedCost + texts); err != nil {
				return nil, err
			}
		}
		ls, err := st.Listed(ctx, m.Ref.ID)
		if err != nil {
			return nil, err
		}
		if mem == nil {
			if err := chargeListed(ctx, ls); err != nil {
				return nil, err
			}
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

// configOf names the configuration a build is made under: the repository, its serving version and its nested ones', the claims, and each
// member's id, serving version and rules in the resolution order. A run reads the members whole when it changed.
func configOf(r BuildRepo, claims string) string {
	h := sha256.New()
	putAll(h, strconv.Itoa(buildRenderVersion), strconv.FormatInt(r.Ref.ID, 10), string(r.Ref.Class), strconv.FormatInt(r.Serving, 10), claims)
	putAll(h, r.Nested...)
	for _, m := range r.Members {
		putAll(h, strconv.FormatInt(m.Ref.ID, 10), string(m.Ref.Class), strconv.FormatInt(m.Serving, 10), m.Rules.Fingerprint())
	}
	return hex.EncodeToString(h.Sum(nil))
}

// fingerprint names the state a build is made from: the configuration (configOf) and each member's stored state. A build is current while
// it is the same.
func fingerprint(cfg string, ms []mstate) string {
	h := sha256.New()
	putAll(h, cfg)
	for _, s := range ms {
		for _, l := range s.listed {
			putAll(h, l.Name, l.InfoMD5, l.Version, l.Platform)
		}
		putAll(h, "|", strconv.FormatBool(s.hasVersions), hex.EncodeToString(s.versions.SHA256[:]), strconv.FormatInt(s.versions.Size, 10))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// putAll adds strings to a hash, each with its end marked.
func putAll(h hash.Hash, ss ...string) {
	for _, s := range ss {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
}

// fetchMissing fetches the versions of each remote member that stored none yet, so that the first build of a new repository, or the one
// after a remote joined it, lists the member's gems. Only a run without an old build of the same configuration calls it: a run after a gem's
// change asks no upstream. A member that stored versions is read as stored: a read keeps it up to date
// (currentBuild). One whose upstream does not answer holds no name in this build, as in a read, and the first read that finds its
// versions stored asks for the build at once (lacksMember).
func fetchMissing(ctx context.Context, st Store, r BuildRepo) error {
	if r.Fetch == nil {
		return nil
	}
	for _, m := range r.Members {
		if m.local() {
			continue
		}
		if _, stored, err := st.StoredBlob(ctx, m.Ref.ID, pathVersions); err != nil {
			return err
		} else if stored {
			continue
		}
		if err := r.Fetch(ctx, m.Ref); err != nil {
			if ctx.Err() != nil {
				return err
			}
			observability.LoggerFrom(ctx).Info("a remote member's versions could not be fetched; the build goes on without its gems",
				"repository", r.Ref.Name.String(), "member", m.Ref.Name.String(), "error", err)
		}
	}
	return nil
}

// lacksMember reports whether a build was made while a remote member had no versions stored that has some now: the build lists none of
// its gems, although the member always had them.
func lacksMember(b rows.Build, ms []mstate) bool {
	return slices.ContainsFunc(ms, func(s mstate) bool {
		return s.hasVersions && slices.Contains(b.Members, s.m.Ref.ID) &&
			!slices.ContainsFunc(b.Cursors, func(c rows.Cursor) bool { return c.Member == s.m.Ref.ID })
	})
}

// readRepo reads the repository of a run and the configuration its build is named after, as they are stored when it runs
// (indexbuild.ReadCurrent, Q-GEMS-38930); ok is false for one that serves no build. A claim stored later asked for a run of its own, which
// finds another digest, unless it is a global claim of a repository outside the build that is withdrawn before the run ends (H-5279).
func readRepo(ctx context.Context, st Store, src BuildSource, repoID int64) (r BuildRepo, cfg string, ok bool, err error) {
	err = indexbuild.ReadCurrent(ctx, src, func(ctx context.Context) (bool, error) {
		if r, ok, err = src.BuildRepository(ctx, repoID); err != nil || !ok || !r.serves() {
			ok = false
			return false, err
		}
		claims, err := st.ClaimsFingerprint(ctx, r.ClaimRepos)
		cfg = configOf(r, claims)
		return true, err
	})
	return r, cfg, ok && err == nil, err
}

// RunIndex is the job rubygems-index of a repository at the time now (R-GEMS-020): the build of a virtual repository's or a filtered
// remote's index, unless it is current. A read's build is held back where it is asked for (Q-GEMS-19940); one that changed gems ask for is held
// back here, as long after the last one as that one took without its wait for an upstream (Q-GEMS-38890).
// whole is a reindex's (R-REPO-016): the build is written anew whether current or not, as if none were stored, every name from its
// first member, each remote member read whole and its cursor set anew, versions with the time of this run.
func RunIndex(ctx context.Context, st Store, src BuildSource, repoID int64, whole bool, now time.Time) error {
	r, cfg, ok, err := readRepo(ctx, st, src, repoID)
	if err != nil || !ok {
		return err
	}
	old, found, err := st.Build(ctx, repoID)
	switch {
	case err != nil:
		return err
	case whole || !found || !old.Built():
		old = rows.Build{}
	}
	if old.Config != cfg {
		if err := fetchMissing(ctx, st, r); err != nil {
			return err
		}
	}
	workmem.Last(ctx).Release() // the run reads no upstream any more
	mem := workmem.NewMeter(ctx, buildChargeStep)
	defer mem.Release()
	started := time.Now()
	states, err := readStates(ctx, st, r.Members, mem)
	if err != nil {
		return err
	}
	fp := fingerprint(cfg, states)
	if old.Fingerprint == fp {
		return nil
	}
	if old.Config == cfg {
		if rest, err := st.BuildPause(ctx, repoID); err != nil || rest > 0 {
			return err
		}
	}
	b := &builder{
		st: st, repo: r.Ref, keepsPackage: r.KeepsPackage, ms: states, old: old, cfg: cfg, now: now.UTC(),
		mem: mem, links: workmem.NewMeter(ctx, buildChargeStep),
	}
	defer b.close() // after PutBuild has read the files
	nb, files, ns, err := b.run(ctx)
	if err != nil {
		return failBuild(ctx, st, repoID, fp, err)
	}
	nb.RepoID, nb.Fingerprint, nb.Config, nb.Started = repoID, fp, cfg, started
	if err := st.PutBuild(ctx, nb, files, ns); err != nil {
		return failBuild(ctx, st, repoID, fp, err)
	}
	return nil
}

// failBuild records that the build of a state failed, so that a request for the same state answers at once; the old build stays served.
// The error is returned, and the job tries again. A run the replica's memory had no room for says nothing of the state and is not recorded.
func failBuild(ctx context.Context, st Store, repoID int64, fp string, err error) error {
	if ctx.Err() != nil || untrusted.NoRoom(err) {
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
	// rewritten says that the run writes versions anew, so that it names no gem that nobody serves (files).
	rewritten bool
	// mem charges what the run holds until its end, links what the specs file that is written keeps; open are the stored files it reads.
	mem, links *workmem.Meter
	open       []io.Closer

	pos     map[int64]int
	locals  map[int64]map[string]index.GemState
	held    map[int64]map[string][]index.Entry
	remotes map[int64]*remoteRead
	// before is the old build's state; prev is it where the configuration is the same, the state a run reads only the changes against.
	before, prev map[string]*servedName
}

// run builds the new state and what changed: the files (versions appended or written anew, names, the specs files and the state) and the
// members of the names.
func (b *builder) run(ctx context.Context) (rows.Build, map[string]io.Reader, rows.NameMembers, error) {
	next, err := b.resolveAll(ctx)
	if err != nil {
		return rows.Build{}, nil, rows.NameMembers{}, err
	}
	nb, files, err := b.files(ctx, next)
	return nb, files, b.members(next), err
}

// members are the names whose member changed since the old build, every name where the run knows no old one, and 0 for a name nobody
// serves any more. The names of a remote with rules all come from itself.
func (b *builder) members(next map[string]*servedName) rows.NameMembers {
	out := rows.NameMembers{Whole: b.before == nil, Rewritten: b.rewritten, Members: map[string]int64{}}
	for n := range b.before {
		if next[n] == nil {
			out.Members[n] = 0
		}
	}
	for n, sv := range next {
		if old := b.before[n]; old == nil || old.member != sv.member {
			out.Members[n] = sv.member
		}
	}
	return out
}

// resolveAll is the state of every name after the run: the old build's with the names resolved again that a member's change can concern.
func (b *builder) resolveAll(ctx context.Context) (map[string]*servedName, error) {
	if err := b.readState(ctx); err != nil {
		return nil, err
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
			return nil, err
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
				return nil, err
			}
			sv, need, err := b.resolve(ctx, n)
			switch {
			case err != nil:
				return nil, err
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
				return nil, err
			}
		}
		pending = later
	}
	return next, nil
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
		cost := int64(0) // of the lines that are made here; the others are charged where they were read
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
				raw, cost = &g, int64(len(g.Versions))*buildEntryCost
			case prev == nil || b.after(prev.member, i):
				// The member did not hold the name at the last run: what it appended since is all it holds.
				if ls := rr.tail[name]; len(ls) > 0 {
					g := applyTail(name, nil, "", ls)
					raw, cost = &g, int64(len(g.Versions))*buildEntryCost
				}
			default:
				return nil, m.Ref.ID, nil
			}
		}
		if raw == nil || len(raw.Versions) == 0 {
			continue
		}
		if sv := serve(m, name, *raw, b.held[m.Ref.ID][name]); sv != nil {
			return sv, 0, b.mem.Add(cost + int64(len(sv.entries))*buildEntryCost + buildNameCost)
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
	data := make([]byte, n)
	if _, err := io.ReadFull(rc, data); err != nil {
		return nil, err
	}
	return data, nil
}

// versionsTooLarge refuses a member's versions past what a build reads; the last build stays served.
func versionsTooLarge() error {
	return errs.E(errs.Unprocessable, errs.CodeContentRefused, "A member's versions is larger than the most a build reads.")
}

// readFrom reads a remote member's stored versions from an offset to its end; release gives its memory back.
func (b *builder) readFrom(ctx context.Context, doc rows.Blob, off int64) (data []byte, release func(), err error) {
	if doc.Size-off > MaxDocumentBytes {
		return nil, nil, versionsTooLarge()
	}
	if release, err = workmem.Charge(ctx, doc.Size-off); err != nil {
		return nil, nil, err
	}
	if data, err = b.readRange(ctx, doc, off, doc.Size-off); err != nil {
		release()
		return nil, nil, err
	}
	return data, release, nil
}

// readTail reads the lines a remote member appended after its cursor.
func (b *builder) readTail(ctx context.Context, rr *remoteRead, s mstate, c rows.Cursor) error {
	data, release, err := b.readFrom(ctx, s.versions, c.Offset)
	if err != nil {
		return err
	}
	defer release()
	end := bytes.LastIndexByte(data, '\n') + 1
	lines, entries, err := b.versionsLines(ctx, s.m, data[:end], c.Entries)
	if err != nil {
		return err
	}
	rr.tail, rr.cursor = lines, c
	if end > 0 {
		c.Offset, c.Entries = c.Offset+int64(end), entries
		rr.cursor = cursorAt(c, data[:end])
	}
	return nil
}

// readAll reads a remote member's stored versions whole: every name folded.
func (b *builder) readAll(ctx context.Context, rr *remoteRead, s mstate) error {
	data, release, err := b.readFrom(ctx, s.versions, 0)
	if err != nil {
		return err
	}
	defer release()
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
	lines, entries, err := b.versionsLines(ctx, s.m, body, 0)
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
	rr.cursor = cursorAt(rows.Cursor{Member: s.m.Ref.ID, Header: string(header), Offset: int64(end), Entries: entries}, data[:end])
	return nil
}

// cursorAt is the cursor c with the last cursorLast bytes before its offset: of what it held and read after it.
func cursorAt(c rows.Cursor, read []byte) rows.Cursor {
	last := c.Last + string(read[max(0, len(read)-cursorLast):])
	c.Last = strings.Clone(last[max(0, len(last)-cursorLast):])
	return c
}

// versionsLines reads the lines of a member's versions by name, as Bundler does; a line it cannot read is left out, and one that is too
// long with a warning, since the gem then lacks versions. entries is how many version entries the file lists before body; the count with
// body's is returned and refused past maxVersionsEntries before a line's entries are read.
func (b *builder) versionsLines(ctx context.Context, m BuildMember, body []byte, entries int) (map[string][]index.VersionsLine, int, error) {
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
		listed := bytes.Count(line, []byte(",")) + 1
		if entries += listed; entries > maxVersionsEntries {
			return nil, 0, versionsTooLarge()
		}
		if err := b.mem.Add(int64(len(line)) + int64(listed)*buildEntryCost + buildNameCost); err != nil {
			return nil, 0, err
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
	before, err := readServed(ctx, b.st, blob, b.mem)
	if errors.Is(err, errStateDamaged) {
		observability.LoggerFrom(ctx).Warn("the state of a repository's built index does not read; the index is built anew",
			"repository", b.repo.Name.String(), "error", err)
		b.old = rows.Build{}
		return nil
	}
	b.before = before
	return err
}

// memberLeft reports whether a member of the old build is none of this run's. The lines appended while it was one name its gems, and who reads
// every member there is now is sent versions as stored, so none of them stays in it (R-GEMS-020).
func (b *builder) memberLeft() bool {
	return slices.ContainsFunc(b.old.Members, func(id int64) bool { _, ok := b.pos[id]; return !ok })
}

// appendLine is the line a run appends for a name whose served lines changed (R-GEMS-020): the removal of each entry no longer served,
// each entry new, and the new MD5; emptyInfoMD5 for a name nobody serves any more. A change of the MD5 alone lists the newest entry again,
// since a line without versions is no line a client reads. ok is false when nothing changed.
func appendLine(name string, old, now *servedName) (index.VersionsLine, bool) {
	var was, is []index.Entry
	oldMD5, md5 := "", emptyInfoMD5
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

// sameServed reports whether two states serve the same lines from the same members.
func sameServed(a, b map[string]*servedName) bool {
	if len(a) != len(b) {
		return false
	}
	for n, x := range a {
		y, ok := b[n]
		if !ok || x.member != y.member || x.md5 != y.md5 || !slices.Equal(x.entries, y.entries) {
			return false
		}
	}
	return true
}
