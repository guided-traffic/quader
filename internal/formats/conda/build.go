package conda

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The built classic index (formats/conda.md R-CONDA-018, Q-CONDA-54 to Q-CONDA-56). A virtual repository's repodata.json of a subdir, and
// a remote's under delivery rules, is built by the job conda-index and stored as a blob, not merged or filtered at each request:
//
//	request  ─▶ the members' stored states (a local's revision, a remote's stored indexes) ─▶ fingerprint
//	         ─▶ the stored build of the same members: served, a virtual's to a caller who reads every member whole (Q-CONDA-8280), a
//	            remote's filtered for a caller whose read depends on the name
//	            (its fingerprint differs: the build is asked for, after conda.virtual_index_interval since the last)
//	         ─▶ none yet: the build is asked for, the request waits for it up to buildWait, then 503
//	job      ─▶ the same stored states ─▶ R-CONDA-017's choice (part, pick) ─▶ repodata.Merge ─▶ repodata.json.zst ─▶ conda_builds
//
// The job runs without a request: it reads what the members stored (RunIndex). The request that asks for a build reads the remote
// members' indexes through their engines first, so that what they stored is current; the build and the request read the same rows, and
// one function (fingerprint) names their state.

// buildRenderVersion is part of a build's fingerprint: a change of what a build writes, or of what the fingerprint takes, raises it.
const buildRenderVersion = 5

// buildWait is how long a request without a build waits for the first one: below conda's read timeout of 60 s [V-doc].
const buildWait = 50 * time.Second

// buildPoll is how often a waiting request reads the build's row.
const buildPoll = 250 * time.Millisecond

// BuildSource is what the job reads of the repository model (the composition root's routing): the repository a build is for, from
// stored configuration, never a caller's.
type BuildSource interface {
	// BuildRepository is the repository of the id as the build of the subdir sees it; ok is false for an id that names no Conda
	// repository.
	BuildRepository(ctx context.Context, repoID int64, subdir string) (r BuildRepo, ok bool, err error)
	// CatchUp returns once what BuildRepository and BuildRepo.KeepsPackage answer from holds every change stored before the call.
	CatchUp(ctx context.Context) error
}

// BuildRepo is a repository a build is for.
type BuildRepo struct {
	Ref formats.RepoRef
	// Serving is the repository's serving version (repositories-and-proxy.md R-REPO-011).
	Serving int64
	// Admitted is false when a virtual repository's own patterns refuse the subdir: it has no index of it to build.
	Admitted bool
	// Nested are the nested virtual repositories a virtual repository's members are reached through (NestedServing).
	Nested []string
	// Members are a virtual repository's members that take part in the subdir, in the resolution order (R-REPO-019 steps 1 to 3 and 5):
	// its local and remote members that are switched on and active.
	Members []BuildMember
	// Rules are a remote's delivery rules, nil for none.
	Rules *rules.Set
	// KeepsPackage is repository.Routing.KeepsPackage of a virtual repository: whether its claims, pin rules and patterns or the member's
	// delivery rules keep the package of exactly this name from a member, as searchguard.KeepsPackage answers a request.
	KeepsPackage func(ctx context.Context, member formats.RepoRef, name string) (bool, error)
}

// NestedServing are the nested virtual repositories the members of the addressed repository are reached through, each with its serving version: their
// patterns, pin rules and switches decide the choice as well (R-REPO-018), so they are part of the state of a build.
func NestedServing(rq *formats.Request) []string {
	var out []string
	for _, n := range rq.Repo.Nested() {
		out = append(out, n.ID+":"+strconv.FormatInt(n.Serving, 10))
	}
	return out
}

// builds reports whether the repository has a built index of the subdir: a virtual repository whose patterns admit it and a remote under
// delivery rules, which without them serves its stored index as it is.
func (r BuildRepo) builds(subdir string) bool {
	return subdir != "" && (r.Ref.Class == formats.Virtual && r.Admitted || r.Ref.Class == formats.Remote && r.Rules != nil)
}

// BuildMember is a member of a virtual repository's build.
type BuildMember struct {
	Ref formats.RepoRef
	// Serving is the member's serving version.
	Serving int64
	// Rules are a remote member's delivery rules, nil for none.
	Rules *rules.Set
}

// stored is what a repository stores of a subdir that a build reads: a local's revision; a remote's shard index and classic index (the
// .zst where it stored one), each the zero StoredDocument when it stored none.
type stored struct {
	rev     rows.Revision
	shards  rows.StoredDocument
	classic rows.StoredDocument
	zst     bool
}

func (s stored) has(d rows.StoredDocument) bool { return d.Size > 0 }

// mstate is a member's stored state of the subdir and, for a platform subdir, of noarch.
type mstate struct {
	m         BuildMember
	sub, arch stored
}

// local reports whether the member is a local repository.
func (s mstate) local() bool { return s.m.Ref.Class == formats.Local }

// readStates reads the members' stored states of a subdir.
func readStates(ctx context.Context, st Store, ms []BuildMember, subdir string) ([]mstate, error) {
	out := make([]mstate, len(ms))
	for i, m := range ms {
		out[i].m = m
		if m.Ref.Class == formats.Local {
			rev, err := st.Revision(ctx, m.Ref.ID)
			if err != nil {
				return nil, err
			}
			out[i].sub.rev = rev
			continue
		}
		docs, err := st.RemoteIndexes(ctx, m.Ref.ID)
		if err != nil {
			return nil, err
		}
		out[i].sub = storedOf(docs, subdir)
		if subdir != noarch {
			out[i].arch = storedOf(docs, noarch)
		}
	}
	return out, nil
}

// storedOf picks a subdir's indexes out of what a remote stores.
func storedOf(docs []rows.StoredDocument, subdir string) stored {
	var s stored
	var plain rows.StoredDocument
	for _, d := range docs {
		switch d.Path {
		case subdir + "/" + FileShardIndex:
			s.shards = d
		case subdir + "/" + FileRepodataZst:
			s.classic, s.zst = d, true
		case subdir + "/" + FileRepodata:
			plain = d
		}
	}
	if !s.zst {
		s.classic = plain
	}
	return s
}

// fingerprint names the state a build of a subdir is made from: the repository, its serving version, those of the nested virtual
// repositories (NestedServing) and the claims of the format, and of each member in the resolution order its id, serving version, delivery rules and stored state. A build is current while it is the same.
func fingerprint(ref formats.RepoRef, serving int64, nested []string, rs *rules.Set, claims, subdir string, ms []mstate) string {
	h := sha256.New()
	put := func(ss ...string) {
		for _, s := range ss {
			_, _ = io.WriteString(h, s)
			_, _ = h.Write([]byte{0})
		}
	}
	doc := func(d rows.StoredDocument) string { return hex.EncodeToString(d.SHA256[:]) }
	put(strconv.Itoa(buildRenderVersion), strconv.FormatInt(ref.ID, 10), string(ref.Class), strconv.FormatInt(serving, 10), rs.Fingerprint(),
		claims, subdir, strconv.Itoa(len(nested)))
	put(nested...)
	for _, s := range ms {
		put(strconv.FormatInt(s.m.Ref.ID, 10), string(s.m.Ref.Class), strconv.FormatInt(s.m.Serving, 10), s.m.Rules.Fingerprint(),
			strconv.FormatInt(s.sub.rev.Revision, 10))
		for _, x := range []stored{s.sub, s.arch} {
			put(doc(x.shards), doc(x.classic), strconv.FormatBool(x.zst))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// memberIDs are the ids of the members in the resolution order: a build serves a request whose members are the same.
func memberIDs(ms []BuildMember) []int64 {
	out := make([]int64, len(ms))
	for i, m := range ms {
		out[i] = m.Ref.ID
	}
	return out
}

// RunIndex is the job conda-index of a repository (R-CONDA-018, R-REPO-016): the build of the classic index of each subdir, of every
// subdir the repository has a build of for a reindex; for a local repository's reindex every name's shard written again from its records
// (H-4101 closed). A subdir whose build is current is left alone, unless the job is a reindex; a subdir built less than interval ago is
// asked for again after the rest of the interval.
func RunIndex(ctx context.Context, st Store, src BuildSource, repoID int64, subdirs []string, reindex bool, interval time.Duration) error {
	if reindex {
		built, err := st.BuildSubdirs(ctx, repoID)
		if err != nil {
			return err
		}
		subdirs = append(subdirs, built...)
	}
	slices.Sort(subdirs)
	subdirs = slices.Compact(subdirs)
	if len(subdirs) == 0 {
		subdirs = []string{""}
	}
	for _, subdir := range subdirs {
		r, claims, ok, err := readRepo(ctx, st, src, repoID, subdir)
		switch {
		case err != nil || !ok:
			return err
		case r.Ref.Class == formats.Local:
			if !reindex {
				return nil
			}
			return reindexLocal(ctx, st, repoID)
		case !r.builds(subdir):
			continue
		}
		if err := buildSubdir(ctx, st, r, claims, subdir, reindex, interval); err != nil {
			return err
		}
	}
	return nil
}

// readRepo reads the repository as the build of the subdir sees it and, where it builds one, the digest of the claims the build is named
// after, as they are stored when the run reads them (indexbuild.ReadCurrent, Q-CONDA-125220); ok is false for an id that names no Conda
// repository.
func readRepo(ctx context.Context, st Store, src BuildSource, repoID int64, subdir string) (r BuildRepo, claims string, ok bool, err error) {
	err = indexbuild.ReadCurrent(ctx, src, func(ctx context.Context) (bool, error) {
		if r, ok, err = src.BuildRepository(ctx, repoID, subdir); err != nil || !ok || !r.builds(subdir) {
			return false, err
		}
		claims, err = st.ClaimsFingerprint(ctx)
		return true, err
	})
	return r, claims, ok, err
}

// buildSubdir builds the classic index of one subdir of a virtual repository or a filtered remote, unless it is current. claims is the
// digest of the claims r was read with (readRepo).
func buildSubdir(ctx context.Context, st Store, r BuildRepo, claims, subdir string, reindex bool, interval time.Duration) error {
	members := buildOrder(r.Members)
	if r.Ref.Class == formats.Remote {
		members = []BuildMember{{Ref: r.Ref, Serving: r.Serving, Rules: r.Rules}}
	}
	states, err := readStates(ctx, st, members, subdir)
	if err != nil {
		return err
	}
	fp := fingerprint(r.Ref, r.Serving, r.Nested, r.Rules, claims, subdir, states)
	old, found, err := st.Build(ctx, r.Ref.ID, subdir)
	switch {
	case err != nil:
		return err
	case reindex || !found || !old.Built():
	case old.Fingerprint == fp:
		return nil
	case time.Since(old.BuiltAt) < interval:
		return st.RequestBuild(ctx, r.Ref.ID, subdir)
	}
	b := rows.Build{RepoID: r.Ref.ID, Subdir: subdir, Fingerprint: fp, Members: memberIDs(members)}
	var write buildWriter
	if r.Ref.Class == formats.Remote {
		write = remoteBuild(ctx, st, states[0], subdir)
	} else if write, err = virtualBuild(ctx, st, r, subdir, states); err != nil {
		return failBuild(ctx, st, b, err)
	}
	var stats []repodata.MergeStats
	if err := st.PutBuild(ctx, b, func(w io.Writer) (err error) {
		stats, err = write(w)
		return err
	}); err != nil {
		return failBuild(ctx, st, b, err)
	}
	logLeftOut(ctx, r.Ref, subdir, members, stats)
	return nil
}

// buildWriter writes a build and returns the merge's counts of each member of the build, in their order.
type buildWriter func(io.Writer) ([]repodata.MergeStats, error)

// logLeftOut says of each member how many records of its index a stored build left out (Q-CONDA-77, Q-CONDA-36220), and why the first that
// was not a duplicate, which no answer to a client does.
func logLeftOut(ctx context.Context, repo formats.RepoRef, subdir string, members []BuildMember, stats []repodata.MergeStats) {
	for i, s := range stats {
		if s.Unreadable+s.Duplicate == 0 {
			continue
		}
		observability.LoggerFrom(ctx).Warn("the built classic index of a Conda repository left out records of a member's index: unreadable are "+
			"those that do not read, are not of the file they stand under or name an address of their own, duplicate those of a file listed before",
			"repository", repo.Name.String(), "subdir", subdir, "member", members[i].Ref.Name.String(),
			"unreadable", s.Unreadable, "duplicate", s.Duplicate, "first", s.First)
	}
}

// failBuild records that the build of a state failed, so that a request for the same state answers at once; the old build stays served.
// The error is returned, and the job tries again.
func failBuild(ctx context.Context, st Store, b rows.Build, err error) error {
	if ctx.Err() != nil {
		return err
	}
	reason := "The classic index could not be built."
	if isMergeTooLarge(err) {
		reason = mergeTooLarge
	} else if e, ok := errs.As(err); ok && e.Detail != "" {
		reason = e.Detail
	}
	return errors.Join(err, st.FailBuild(ctx, b.RepoID, b.Subdir, b.Fingerprint, reason))
}

// remoteBuild writes a remote's classic index under its rules: the records of the versions they deliver (R-CONDA-015), compressed.
func remoteBuild(ctx context.Context, st Store, s mstate, subdir string) buildWriter {
	member := repodata.Member{Keep: classicKeep(s.m.Rules, nil)}
	if s.sub.has(s.sub.classic) {
		member.Open = storedOpener(st, s.sub.classic, s.sub.zst)
	}
	return func(w io.Writer) ([]repodata.MergeStats, error) {
		return writeMerged(ctx, w, subdir, []repodata.Member{member}, true)
	}
}

// storedOpener opens a stored classic index decompressed.
func storedOpener(st Store, d rows.StoredDocument, zst bool) func(context.Context) (io.ReadCloser, error) {
	doc := storedDocument(st, d)
	return func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, zst) }
}

// storedDocument is a stored index as the engine hands one out, read through the data port.
func storedDocument(st Store, d rows.StoredDocument) *formats.RemoteDocument {
	return &formats.RemoteDocument{
		Digest: d.SHA256, Size: d.Size,
		Open: func(ctx context.Context) (io.ReadCloser, error) { return st.OpenDocument(ctx, d) },
	}
}

// virtualBuild makes R-CONDA-017's choice of a virtual repository's subdir from the members' stored states, with the claims of the
// repository model, and returns the writer of the merge it keeps: the code of the request's choice (choice, part, pick) and of its merge
// (mergeMembers), with the members' stored indexes in place of the engine's.
func virtualBuild(ctx context.Context, st Store, r BuildRepo, subdir string, states []mstate) (buildWriter, error) {
	bodies := workmem.NewMeter(ctx, classicChargeStep) // the members' shard indexes, until the choice is made
	defer bodies.Release()
	v := &vview{subdir: subdir, ms: make([]*vmember, len(states))}
	for i, s := range states {
		m := &vmember{
			pm:  formats.PlannedMember{Member: s.m.Ref, Tier: formats.TierRemote, Position: i},
			set: s.m.Rules, rev: s.sub.rev,
		}
		if s.local() {
			m.pm.Tier = formats.TierLocal
		} else {
			var err error
			if m.sub, err = storedHeld(ctx, st, bodies, s.sub, s.m.Rules); err != nil {
				return nil, err
			}
			if subdir != noarch {
				if m.arch, err = storedHeld(ctx, st, bodies, s.arch, s.m.Rules); err != nil {
					return nil, err
				}
			}
			if s.sub.has(s.sub.classic) {
				m.classic = storedDocument(st, s.sub.classic)
				m.classicZst = s.sub.zst
			}
		}
		v.ms[i] = m
	}
	keeps := func(ctx context.Context, m *vmember, name string) (bool, error) {
		if r.KeepsPackage == nil {
			return false, nil
		}
		return r.KeepsPackage(ctx, m.pm.Member, name)
	}
	c, err := choice(ctx, st, v, [32]byte{}, repodata.MaxMergedNames, keeps)
	if err != nil {
		return nil, err
	}
	v.c = c
	members, err := v.mergeMembers(st, vreads{}, func(m *vmember) (func(context.Context) (io.ReadCloser, error), error) {
		if m.classic == nil {
			return nil, nil
		}
		doc, zst := m.classic, m.classicZst
		return func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, zst) }, nil
	})
	if err != nil {
		return nil, err
	}
	return func(w io.Writer) ([]repodata.MergeStats, error) { return writeMerged(ctx, w, subdir, members, true) }, nil
}

// storedHeld is what a remote member holds of a subdir as the build reads it (Q-CONDA-56): without rules its stored shard index, else its
// classic index; under rules the names of its stored classic index that the rules deliver a version of (classicNames), and where it
// stored none, the names of its shard index the rules do not refuse whole. The shard index it returns is charged to bodies.
func storedHeld(ctx context.Context, st Store, bodies *workmem.Meter, s stored, set *rules.Set) (vheld, error) {
	switch {
	case s.has(s.shards) && (set == nil || !s.has(s.classic)):
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		if err := work.Add(s.shards.Size); err != nil {
			return vheld{}, err
		}
		rc, err := st.OpenDocument(ctx, s.shards)
		if err != nil {
			return vheld{}, err
		}
		body, err := readBounded(rc, maxShardBytes, "shard index")
		_ = rc.Close()
		if err != nil {
			return vheld{}, err
		}
		if set != nil {
			if body, err = filterIndex(ctx, work, body, func(name string) bool { return set.Package(name).Delivered }); err != nil {
				return vheld{}, err
			}
		}
		if err := bodies.Add(int64(len(body))); err != nil {
			return vheld{}, err
		}
		return vheld{how: heldShards, index: served{body: body}}, nil
	case s.has(s.classic):
		return vheld{how: heldClassic, classic: storedDocument(st, s.classic), zst: s.zst}, nil
	}
	return vheld{how: heldNone}, nil
}

// reindexLocal writes every name's shard of a local repository again from its live records, a subdir per transaction under one raise of
// the revision (R-REPO-016, R-CONDA-010): what a failure left behind the records is current again, and a name without a live file loses
// its shard.
func reindexLocal(ctx context.Context, st Store, repoID int64) error {
	names, err := st.IndexedNames(ctx, repoID)
	if err != nil {
		return err
	}
	for len(names) > 0 {
		subdir := names[0].Subdir
		n := 1
		for n < len(names) && names[n].Subdir == subdir {
			n++
		}
		batch := names[:n]
		names = names[n:]
		if err := st.Update(ctx, func(tx formats.Tx) error {
			rev, err := st.RaiseRevision(ctx, tx, repoID)
			if err != nil {
				return err
			}
			for _, x := range batch {
				if err := writeShard(ctx, tx, st, repoID, subdir, x.Name, rev.ChangedAt, nil); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// buildOrder sorts a virtual repository's members as the request's view does: local before remote, each in its place.
func buildOrder(ms []BuildMember) []BuildMember {
	out := slices.Clone(ms)
	slices.SortStableFunc(out, func(a, b BuildMember) int {
		return cmp.Compare(tierOf(a.Ref.Class), tierOf(b.Ref.Class))
	})
	return out
}

func tierOf(c formats.Class) formats.Tier {
	if c == formats.Local {
		return formats.TierLocal
	}
	return formats.TierRemote
}
