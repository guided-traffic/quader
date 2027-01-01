package deb

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The build of a virtual repository's indexes (R-DEB-025, R-DEB-026): the members' indexes are merged as streams, in member order, with a
// bounded set of what was kept, into one index per suite, component and architecture, which is signed with the virtual repository's own
// key and published through the port like a local repository's.

// The reasons of a build that merges nothing and keeps the previous generation (R-DEB-025).
const (
	ReasonMemberUnverified  = "member_unverified"
	ReasonMemberExpired     = "member_expired"
	ReasonMemberRollback    = "member_rollback"
	ReasonMemberUnavailable = "member_unavailable"
	// ReasonMemberInvalid is a member's index that does not open, read or merge.
	ReasonMemberInvalid = "member_invalid"
)

// memberError is the failure of a member whose release may not be merged, that could not be asked and has no stored copy, or whose index
// does not read.
type memberError struct{ reason, member, detail string }

func (e *memberError) Error() string {
	s := e.reason + ": " + e.member
	if e.detail != "" {
		s += " (" + e.detail + ")"
	}
	return s
}

// VirtualMember is a member of a virtual repository as the build walks it, in the order of R-REPO-019 step 5.
type VirtualMember struct {
	ID  int64
	Key string
	// Name is the member as the member list writes it (repository.MemberRef): the key of a repository of the own project, upstream/<key>
	// of one of the project upstream. The build keeps its records per member under it, so two members of one key are two records (H-727).
	Name  string
	Class string
	Ref   items.RepoRef
	// Delivery is a remote member's compiled delivery rules from the repository snapshot (remote-curation.md R-CUR-001, R-DEB-036): the
	// merge leaves out the paragraphs whose binary package and version they refuse, and their fingerprint is an input of the suite's, so
	// a change of the rules rebuilds the merge. Nil for a member that delivers everything, which costs the merge nothing.
	Delivery *rules.Set
}

// VirtualRepo is a virtual Debian repository as a build reads it from the repository model: its names, the settings of its indexes, its
// members in order and a fingerprint of the configuration that decides the merge (the repository's version and its members', and the
// claims).
type VirtualRepo struct {
	Ref                               items.RepoRef
	Project, Key                      string
	Settings                          index.Settings
	Suites, Components, Architectures []string
	Members                           []VirtualMember
	Fingerprint                       string
}

// VirtualRepos looks a virtual repository up and answers which members serve a package name, on stored configuration only: the patterns,
// the pin rules, the claims and the priority members (R-REPO-019 steps 2, 3 and 5), never the caller (Q-DEB-19). Allowed names the
// members by their full names (VirtualMember.Name). CatchUp returns once both answer from every change stored before the call.
type VirtualRepos interface {
	indexbuild.Catcher
	Virtual(ctx context.Context, id int64) (VirtualRepo, bool, error)
	Allowed(ctx context.Context, id int64, name string) (map[string]bool, error)
}

// MemberIndexes reads a generated item of a local member: the index files of its published generation.
type MemberIndexes interface {
	Open(ctx context.Context, repo items.RepoRef, path string) (rc io.ReadCloser, found bool, err error)
}

// maxIndexRead bounds the decompressed index of a local member read by a merge (R-DEB-034).
const maxIndexRead = 1 << 30

// memberInput is one member's contribution to a suite: a local member's published generation, or a remote member's verified release.
type memberInput struct {
	m     VirtualMember
	local *rows.LocalSuite
	// remote
	rel  rows.Release
	dir  string
	refs map[string]rows.IndexRef
	up   discover.Upstream
}

// virtualInputs is what a build compared and stored with the generation (R-DEB-026). Members holds a record per member under its full
// name (VirtualMember.Name); record and put are the only ways in.
type virtualInputs struct {
	Fingerprint string                  `json:"fingerprint"`
	Members     map[string]memberRecord `json:"members"`
}

// record is the member's record of the build that wrote in.
func (in virtualInputs) record(m VirtualMember) (memberRecord, bool) {
	rec, ok := in.Members[m.Name]
	return rec, ok
}

// put records the member's input.
func (in *virtualInputs) put(m VirtualMember, rec memberRecord) {
	if in.Members == nil {
		in.Members = map[string]memberRecord{}
	}
	in.Members[m.Name] = rec
}

type memberRecord struct {
	// Date is the Date of the release the build merged (Q-DEB-43); Identity the address it was fetched from.
	Date       string `json:"date,omitempty"`
	Identity   string `json:"identity,omitempty"`
	Release    string `json:"release,omitempty"`
	Generation int64  `json:"generation,omitempty"`
	// Held are the files of a remote member the build kept listing after its upstream's index dropped them (R-DEB-025, Q-REPO-494),
	// sorted: the next build's check asks whether the member still holds them, so a file that leaves the cache rebuilds the index.
	Held []rows.HeldFile `json:"held,omitempty"`
	// Cache is the state of a remote member's cache (VirtualStore.CacheState), an input of the cached-only index: a package file that
	// enters or leaves the cache rebuilds it (Q-DEB-148).
	Cache string `json:"cache,omitempty"`
}

// mergedDates reads the Date of each remote member's release from the inputs a virtual suite's last build recorded, by the member's full
// name (VirtualMember.Name): what
// the index state read shows beside the member, so that a member frozen on an old release is seen (H-727). A local member's record has
// no Date; inputs that are absent or do not read give none.
func mergedDates(inputs json.RawMessage) map[string]time.Time {
	var in virtualInputs
	if len(inputs) == 0 || json.Unmarshal(inputs, &in) != nil {
		return nil
	}
	var out map[string]time.Time
	for name, rec := range in.Members {
		d, err := time.Parse(time.RFC3339, rec.Date)
		if rec.Date == "" || err != nil {
			continue
		}
		if out == nil {
			out = map[string]time.Time{}
		}
		out[name] = d.UTC()
	}
	return out
}

// readVirtual reads a virtual repository for its build, its members, settings and the claims' digest as they are stored when the build runs
// (indexbuild.ReadCurrent, Q-DEB-90140); ok is false for an id that names none.
func (x *Indexer) readVirtual(ctx context.Context, repoID int64) (vr VirtualRepo, ok bool, err error) {
	err = indexbuild.ReadCurrent(ctx, x.Virtual, func(ctx context.Context) (bool, error) {
		vr, ok, err = x.Virtual.Virtual(ctx, repoID)
		return ok, err
	})
	return vr, ok, err
}

func (x *Indexer) snapshotVirtual(ctx context.Context, vr VirtualRepo) (rows.VirtualInputs, error) {
	var locals []int64
	for _, m := range vr.Members {
		if m.Class == "local" {
			locals = append(locals, m.ID)
		}
	}
	var in rows.VirtualInputs
	err := x.Store.virtualStore.o.DB.InTx(ctx, func(tx meta.Tx) (err error) {
		in, err = x.Store.VirtualInputs(ctx, tx, vr.Ref.ID, locals)
		return err
	})
	return in, err
}

// servedSuites are the suites of a virtual repository, sorted: those of deb.suites and those of its local members (R-DEB-025).
func servedSuites(vr VirtualRepo, in rows.VirtualInputs) []string {
	out := slices.Clone(vr.Suites)
	for _, m := range vr.Members {
		for _, ls := range in.Locals[m.ID] {
			out = append(out, ls.Suite)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// buildVirtual builds the suites a virtual repository serves (servedSuites).
func (x *Indexer) buildVirtual(ctx context.Context, vr VirtualRepo, args indexjob.Args) error {
	in, err := x.snapshotVirtual(ctx, vr)
	if err != nil {
		return err
	}
	wanted := servedSuites(vr, in)
	have := map[string]bool{}
	for _, s := range in.Suites {
		have[s.Suite.Suite] = true
	}
	var missing []string
	for _, s := range wanted {
		if !have[s] {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		if err := x.Store.EnsureSuites(ctx, vr.Ref.ID, missing); err != nil {
			return err
		}
		if in, err = x.snapshotVirtual(ctx, vr); err != nil {
			return err
		}
	}
	repo := IndexRepo{Ref: vr.Ref, Project: vr.Project, Key: vr.Key, Settings: vr.Settings}
	var first error
	room := indexjob.NewRoom(x.Log, x.sleep)
	for _, s := range wanted {
		var vs rows.VirtualSuite
		started := time.Now()
		tried := false
		outcome, err := room.Build(ctx, func() (string, error) {
			if tried { // what was read before the wait is old
				again, err := x.snapshotVirtual(ctx, vr)
				if err != nil {
					return indexbuild.OutcomeFailed, err
				}
				in = again
			}
			tried, vs = true, virtualSuiteOf(in, s)
			return x.virtualSuite(ctx, vr, in, vs, args.Full)
		})
		err = x.endSuite(ctx, repo, vs.Suite, outcome, err, started)
		var me *memberError
		if first == nil && !errors.As(err, &me) {
			// A member that may not be merged is a state the next change of the member fixes; any other failure is retried.
			first = err
		}
	}
	// A suite no longer served (a suite taken out of deb.suites whose local members lost it) goes.
	pub := x.publisher()
	for _, vs := range in.Suites {
		if slices.Contains(wanted, vs.Suite.Suite) || pub == nil {
			continue
		}
		if err := x.dropSuite(ctx, pub, repo, vs.Suite, generationsOf(vs.Generations)); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// virtualSuiteOf is the row of a suite as the snapshot read it.
func virtualSuiteOf(in rows.VirtualInputs, suite string) rows.VirtualSuite {
	for _, s := range in.Suites {
		if s.Suite.Suite == suite {
			return s
		}
	}
	return rows.VirtualSuite{}
}

// memberInputs reads every member's input of a suite, puts each one's record into curr, and returns the parts and the earliest
// Valid-Until of the members' releases.
func (x *Indexer) memberInputs(ctx context.Context, vr VirtualRepo, in rows.VirtualInputs, suite string, prev virtualInputs, curr *virtualInputs) ([]memberInput, *time.Time, error) {
	var parts []memberInput
	var validUntil *time.Time
	for _, m := range vr.Members {
		part, rec, until, err := x.memberInput(ctx, vr, in, m, suite, prev)
		if err != nil {
			return nil, nil, err
		}
		if part == nil {
			continue
		}
		if part.local == nil {
			if rec.Cache, err = x.Store.CacheState(ctx, m.ID); err != nil {
				return nil, nil, err
			}
		}
		parts = append(parts, *part)
		curr.put(m, rec)
		if until != nil && (validUntil == nil || until.Before(*validUntil)) {
			validUntil = until
		}
	}
	return parts, validUntil, nil
}

// suiteUnchanged reports whether the build of a virtual suite only records its check (R-DEB-026): the suite's last build published, no
// change of its row waits for a build, no restore withholds its index and the fingerprint of the inputs is the one recorded with it. A full
// build merges and publishes again whatever its inputs are.
func suiteUnchanged(row rows.Suite, recorded, inputs string, full bool) bool {
	return !full && row.Hold == "" && row.Generation > 0 && row.State != indexjob.StateFailed && row.ChangeSeq <= row.BuiltSeq && recorded == inputs
}

// virtualSuite merges, signs and publishes one suite of a virtual repository, or records that its inputs did not change. It compares the
// inputs with the keys of its start and opens the keys once the members are merged, as a local build does (publishSuite): a key withdrawn
// meanwhile signs nothing, and the record names the keys that signed.
func (x *Indexer) virtualSuite(ctx context.Context, vr VirtualRepo, in rows.VirtualInputs, vs rows.VirtualSuite, full bool) (string, error) {
	suite := vs.Suite.Suite
	var prev virtualInputs
	_ = json.Unmarshal(vs.Suite.Inputs, &prev) //nolint:errcheck // inputs we wrote; an unreadable record is no record
	pub := x.publisher()
	if pub == nil {
		return indexbuild.OutcomeFailed, errors.New("deb: the publication port is not available on this replica")
	}
	signers, err := x.checkKey(ctx, vr.Ref.ID)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	curr := virtualInputs{Members: map[string]memberRecord{}}
	parts, validUntil, err := x.memberInputs(ctx, vr, in, suite, prev, &curr)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	workmem.Last(ctx).Release() // the members' releases are read
	archs := slices.DeleteFunc(slices.Clone(vr.Architectures), func(a string) bool { return a == index.All })
	if err := x.stillHeld(ctx, vr, prev, &curr); err != nil {
		return indexbuild.OutcomeFailed, err
	}
	curr.Fingerprint = fingerprintOf(vr, suite, curr.Members, validUntil, signers)
	raw, err := json.Marshal(curr)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	if suiteUnchanged(vs.Suite, prev.Fingerprint, curr.Fingerprint, full) {
		err := x.Store.virtualStore.o.DB.InTx(ctx, func(tx meta.Tx) error {
			return x.Store.RecordCheck(ctx, tx, vr.Ref.ID, suite, raw, time.Now())
		})
		return indexbuild.OutcomeUnchanged, err
	}

	spools := indexjob.NewSpools(pub, x.log())
	defer spools.Close()
	sm := &suiteMerge{
		x: x, vr: vr, suite: suite, spools: spools, parts: parts, current: currentFiles(vs.Generations),
		allowed: map[string]map[string]bool{}, held: map[string][]rows.HeldFile{},
		cachedOnly: slices.ContainsFunc(parts, func(p memberInput) bool { return p.local == nil }),
	}
	var main, cached spooledFiles
	for _, comp := range vr.Components {
		for _, arch := range append(slices.Clone(archs), index.All) {
			if err := sm.index(ctx, comp, arch, &main, &cached); err != nil {
				return indexbuild.OutcomeFailed, err
			}
		}
	}
	keys, date, err := x.signersAndDate(ctx, vs.Suite)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	set := vr.Settings
	set.Description = vr.Project + "/" + vr.Key + " " + suite
	built, err := main.assemble(suite, archs, vr.Components, set, date, validUntil)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	var cachedOnly *builtSuite
	if sm.cachedOnly {
		if cachedOnly, err = cached.assemble(suite, archs, vr.Components, set, date, validUntil); err != nil {
			return indexbuild.OutcomeFailed, err
		}
	}
	// The record names the files this generation holds, so that the next check asks about them (stillHeld).
	for name, rec := range curr.Members {
		rec.Held = sortedHeld(sm.held[name])
		curr.Members[name] = rec
	}
	curr.Fingerprint = fingerprintOf(vr, suite, curr.Members, validUntil, fingerprints(keys))
	if raw, err = json.Marshal(curr); err != nil {
		return indexbuild.OutcomeFailed, err
	}
	repo := IndexRepo{Ref: vr.Ref, Project: vr.Project, Key: vr.Key, Settings: vr.Settings}
	outcome, err := x.publishBuilt(ctx, pub, repo, vs.Suite, vs.Generations, in.Now, built, cachedOnly, date, keys, true, raw, nil, sm.current)
	if err != nil || outcome != indexbuild.OutcomePublished {
		return outcome, err
	}
	x.enqueueParses(ctx, parts, base(archs, vr.Components))
	return outcome, nil
}

// currentFiles are the files of the published generation, nil before the first.
func currentFiles(gens []rows.GenerationRow) map[string]string {
	var current map[string]string
	for _, g := range gens {
		if g.SupersededAt == nil {
			current = g.Files
		}
	}
	return current
}

// suiteMerge is the merge of one suite of a virtual repository: its members' inputs, the previous generation's files, the decisions on the
// names asked so far and the files it kept listing that a remote member's upstream dropped (R-DEB-025).
type suiteMerge struct {
	x     *Indexer
	vr    VirtualRepo
	suite string
	// spools takes the merged files.
	spools  *indexjob.Spools
	parts   []memberInput
	current map[string]string
	allowed map[string]map[string]bool
	// err is the first failure of a decision; the merge that asked stops with it.
	err error
	// held are the files the merge kept listing of each remote member that its upstream dropped, by the member's full name.
	held map[string][]rows.HeldFile
	// cachedOnly says that the merge writes the cached-only index beside each index: a remote member takes part in the suite (Q-DEB-148).
	cachedOnly bool
}

// keeps decides a member's paragraph: a remote member's delivery rules first, which read no row (R-DEB-036), then the patterns, pin rules
// and claims of the virtual repository.
func (m *suiteMerge) keeps(ctx context.Context, mem VirtualMember, name, version string) bool {
	if set := mem.Delivery; set != nil && !set.Decide(name, version).Delivered {
		return false
	}
	allowed, ok := m.allowed[name]
	if !ok {
		var err error
		if allowed, err = m.x.Virtual.Allowed(ctx, m.vr.Ref.ID, name); err != nil && m.err == nil {
			m.err = err
		}
		m.allowed[name] = allowed
	}
	return allowed[mem.Name]
}

// index merges the index of one component and architecture into main: the members' paragraphs in member order, then what a remote member
// holds that no member lists now: the paragraphs its previous generation listed (mergeHeld), then the files whose suite and component the
// member recorded when it cached them (mergeRecorded). With cachedOnly, the same pass writes the cached-only index into cached (Q-DEB-148).
func (m *suiteMerge) index(ctx context.Context, comp, arch string, main, cached *spooledFiles) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base := comp + "/binary-" + arch + "/Packages"
	w, err := newPackagesFile(ctx, m.spools, m.vr.Settings.XZ)
	if err != nil {
		return err
	}
	seen := index.NewSeen(0)
	var variant *index.Variant
	var wv *packagesFile
	if m.cachedOnly {
		if wv, err = newPackagesFile(ctx, m.spools, m.vr.Settings.XZ); err != nil {
			return err
		}
		variant = &index.Variant{W: wv, Seen: index.NewSeen(0)}
	}
	// The index of an architecture lists the architecture all packages too (Q-DEB-110): a member's own index of the architecture first,
	// then its binary-all, in which an upstream may keep them alone. The set of kept packages drops what both list.
	sources := []string{base}
	if arch != index.All {
		sources = append(sources, comp+"/binary-"+index.All+"/Packages")
	}
	for _, part := range m.parts {
		if err := m.mergeMember(ctx, part, sources, w, seen, m.variantOf(ctx, part, variant)); err != nil {
			return err
		}
	}
	if _, ok := m.current[base+".gz"]; ok {
		if err := errors.Join(m.mergeHeld(ctx, "dists/"+m.suite+"/"+base+".gz", w, seen, variant), m.err); err != nil {
			return err
		}
	}
	if err := m.mergeRecorded(ctx, comp, arch, w, seen, variant); err != nil {
		return err
	}
	if err := main.add(base, w); err != nil || wv == nil {
		return err
	}
	return cached.add(base, wv)
}

// mergeMember merges the paragraphs of the member's indexes at sources (<component>/binary-<arch>/Packages) into w, and into v where it is
// not nil, below the member's path members/<member tag>/.
func (m *suiteMerge) mergeMember(ctx context.Context, part memberInput, sources []string, w index.ParagraphSink, seen *index.Seen, v *index.Variant) error {
	tag := membertag.Of(part.m.ID)
	for _, source := range sources {
		r, ok, err := m.x.openMemberIndex(ctx, part, m.suite, source)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		_, err = index.MergeMember(ctx, w, seen, tag, r, func(name, version string) bool { return m.keeps(ctx, part.m, name, version) }, v)
		_ = r.Close()
		workmem.Last(ctx).Release() // the index is merged; what follows holds none of it
		if errors.Is(err, index.ErrMemberIndex) && m.err == nil && r.stored.err == nil && ctx.Err() == nil && !untrusted.NoRoom(err) {
			return &memberError{reason: ReasonMemberInvalid, member: part.m.Name, detail: err.Error()}
		}
		if err = errors.Join(err, m.err); err != nil {
			return fmt.Errorf("the merge of member %s: %w", part.m.Name, err)
		}
	}
	return nil
}

// variantOf is the cached-only index as one member's merge writes it: a local member's paragraphs as they are, a remote member's where
// the member holds the file (HeldLive, a batch at a time). Nil when the merge writes no cached-only index.
func (m *suiteMerge) variantOf(ctx context.Context, part memberInput, v *index.Variant) *index.Variant {
	if v == nil {
		return nil
	}
	pv := &index.Variant{W: v.W, Seen: v.Seen}
	if part.local == nil {
		pv.Holds = func(files []rows.HeldFile) ([]bool, error) { return m.x.Store.HeldLive(ctx, part.m.ID, files) }
	}
	return pv
}

// base lists the index paths of a suite a member's rows are parsed for.
func base(archs, comps []string) []string {
	var out []string
	for _, c := range comps {
		for _, a := range append(slices.Clone(archs), index.All) {
			out = append(out, c+"/binary-"+a+"/Packages")
		}
	}
	return out
}

// enqueueParses asks for the parse of every index of a remote member that the merge read, so that the shadowing check has rows in the
// virtual repository's scope (R-DEB-023, R-DEB-026). The parse job skips an index whose rows are current.
func (x *Indexer) enqueueParses(ctx context.Context, parts []memberInput, paths []string) {
	for _, part := range parts {
		if part.local != nil {
			continue
		}
		for _, p := range paths {
			if _, ok := part.refs[p]; !ok {
				continue
			}
			if err := x.Store.virtualStore.o.DB.InTx(ctx, func(tx meta.Tx) error {
				return x.Store.EnqueueParse(ctx, tx, part.m.ID, part.dir, p)
			}); err != nil {
				x.log().Warn("the parse of a remote member's index could not be enqueued", "member", part.m.Name, "index", p, "error", err)
			}
		}
	}
}

// memberInput finds what one member contributes to a suite: nothing (nil) when a local member has no such suite, when deb.suites does not
// name the suite for a remote or its upstream does not have it, or the member's published generation or verified release with the record of it. A release that may not be merged is a
// memberError (R-DEB-025).
func (x *Indexer) memberInput(ctx context.Context, vr VirtualRepo, in rows.VirtualInputs, m VirtualMember, suite string, prev virtualInputs) (*memberInput, memberRecord, *time.Time, error) {
	switch m.Class {
	case "local":
		for i, ls := range in.Locals[m.ID] {
			if ls.Suite != suite {
				continue
			}
			if ls.Withheld {
				// The member's generation is a backup's and names a file the restore's replay took out: it is merged once the member's next
				// build published, whose commit queues this one again (Q-ARCH-1534).
				return nil, memberRecord{}, nil, &memberError{reason: indexjob.ReasonMemberWithheld, member: m.Name, detail: "its index is built again after a restore"}
			}
			return &memberInput{m: m, local: &in.Locals[m.ID][i]}, memberRecord{Generation: ls.Generation}, nil, nil
		}
		return nil, memberRecord{}, nil, nil
	case "remote":
		// The settings are the whole scope of the remote members: the shadowing check asks a remote in the suites of deb.suites
		// (nameScope of the format), so a suite only a local member brings holds the local members' packages alone (R-DEB-023).
		if !slices.Contains(vr.Suites, suite) {
			return nil, memberRecord{}, nil, nil
		}
		return x.remoteMember(ctx, vr, m, suite, prev, in.Now)
	}
	return nil, memberRecord{}, nil, nil
}

func (x *Indexer) remoteMember(ctx context.Context, vr VirtualRepo, m VirtualMember, suite string, prev virtualInputs, now time.Time) (*memberInput, memberRecord, *time.Time, error) {
	none := memberRecord{}
	if x.Remote == nil {
		return nil, none, nil, &memberError{reason: ReasonMemberUnavailable, member: m.Name, detail: "this replica builds no remote members"}
	}
	info, ok, err := x.Remote.repo(ctx, m.ID)
	if err != nil {
		return nil, none, nil, err
	}
	if !ok || info.Class != "remote" {
		return nil, none, nil, nil
	}
	if !info.Keys.Set() {
		return nil, none, nil, &memberError{reason: ReasonMemberUnverified, member: m.Name, detail: "no upstream keys"}
	}
	up, err := x.Remote.Background.Upstream(ctx, m.ID, "virtual-"+vr.Key)
	if err != nil {
		return nil, none, nil, &memberError{reason: ReasonMemberUnavailable, member: m.Name, detail: err.Error()}
	}
	dir := "dists/" + suite
	// The engine decides whether its stored copy is fresh and revalidates it when it is not; a copy of the upstream that the keys do not
	// verify is not stored, and the build says so instead of merging the older copy it still holds (R-DEB-025).
	ferr := x.Remote.fetchRelease(ctx, up, info, m.ID, dir)
	if refused := refusedRelease(m, ferr); refused != nil {
		return nil, none, nil, refused
	}
	rel, has, err := x.Store.Release(ctx, m.ID, dir)
	if err != nil {
		return nil, none, nil, err
	}
	switch {
	case has && rel.VerifiedBy != "":
		// A member that failed transiently (ferr) contributes its stored copy.
	case ferr != nil:
		return nil, none, nil, &memberError{reason: ReasonMemberUnavailable, member: m.Name, detail: ferr.Error()}
	case has:
		return nil, none, nil, &memberError{reason: x.Remote.unusedReason(ctx, up, info, rel), member: m.Name}
	default:
		return nil, none, nil, nil // the upstream has no such suite: the member contributes nothing and is no failure
	}
	// The stored copy was verified when the engine stored it (VerifiedBy); the text is read from the same copy to take its Valid-Until.
	parsed, err := x.Remote.releaseText(ctx, up, dir, now)
	if err != nil {
		return nil, none, nil, &memberError{reason: ReasonMemberUnverified, member: m.Name, detail: "the stored release does not read"}
	}
	rec, until, err := admitRelease(m, rel, parsed, info.AcceptExpiredReleases, prev, now)
	if err != nil {
		return nil, none, nil, err
	}
	files, err := x.Store.Files(ctx, m.ID, dir)
	if err != nil {
		return nil, none, nil, err
	}
	refs := map[string]rows.IndexRef{}
	for _, r := range rows.PreferredIndexes(files, false) {
		refs[r.Path] = r
	}
	return &memberInput{m: m, rel: rel, dir: dir, refs: refs, up: up}, rec, until, nil
}

// unusedReason is why the stored release of a member carries no mark of a key: its Valid-Until has passed, for a member that does not take
// such a release (Q-DEB-91000), or no current key verifies it.
func (j *RemoteJobs) unusedReason(ctx context.Context, up discover.Upstream, info repoInfo, rel rows.Release) string {
	body, found, err := storedDocument(ctx, up, join(rel.Dir, rel.Document))
	if err == nil && found && !info.AcceptExpiredReleases && pastDate(rel.Document, body, j.now()) {
		return ReasonMemberExpired
	}
	return ReasonMemberUnverified
}

// refusedRelease is why a member whose fill refused the upstream's release is not merged (R-DEB-025): its Valid-Until has passed, it is older
// than the newest one the member verified while the member holds none (R-DEB-019), or it is no release a key verifies. It is nil for no error
// and for a fetch that failed otherwise.
func refusedRelease(m VirtualMember, err error) error {
	e, ok := errs.As(err)
	if !ok || (e.Code != errs.CodeDebUpstreamSignatureInvalid && e.Code != errs.CodeDebReleaseInvalid) {
		return nil
	}
	reason := ReasonMemberUnverified
	if _, expired := release.Expired(err); expired {
		reason = ReasonMemberExpired
	} else if errors.Is(err, release.ErrRolledBack) {
		reason = ReasonMemberRollback
	}
	return &memberError{reason: reason, member: m.Name, detail: e.Code}
}

// admitRelease applies the rules of R-DEB-025 to the verified release a remote member holds: an expired one is not merged, nor one
// older than the Date the last build recorded for the address the release was fetched from (Q-DEB-43, Q-DEB-45090). It returns the record of the release for the next build
// and its Valid-Until, if it has one. A member that accepts releases past their Valid-Until hands none on, passed or not: its date would
// expire the virtual repository's own Release (Q-DEB-23061). A record of another address is not compared, and
// one of a member that left is not carried over, because the next record holds the members of that build only.
func admitRelease(m VirtualMember, rel rows.Release, parsed *release.Release, acceptExpired bool, prev virtualInputs, now time.Time) (memberRecord, *time.Time, error) {
	var until *time.Time
	if err := parsed.CheckValidUntil("", now, acceptExpired); err != nil {
		return memberRecord{}, nil, &memberError{reason: ReasonMemberExpired, member: m.Name}
	}
	if !acceptExpired && !parsed.ValidUntil.IsZero() {
		until = &parsed.ValidUntil
	}
	rec := memberRecord{Identity: rel.Upstream, Release: hex.EncodeToString(rel.SHA256[:])}
	if rel.ReleaseDate != nil {
		rec.Date = rel.ReleaseDate.UTC().Format(time.RFC3339)
		if old, ok := prev.record(m); ok && rel.Upstream != "" && old.Identity == rel.Upstream && old.Date != "" {
			if recorded, perr := time.Parse(time.RFC3339, old.Date); perr == nil && rel.ReleaseDate.Before(recorded) {
				return memberRecord{}, nil, &memberError{reason: ReasonMemberRollback, member: m.Name}
			}
		}
	}
	return rec, until, nil
}

// memberIndex is a member's index as a plain stream over its stored file.
type memberIndex struct {
	io.Reader
	stored *storedIndex
}

func (i *memberIndex) Close() error { return i.stored.Close() }

// storedIndex is the stored file of an index. It keeps the error that ended its read, so that a store that failed or a build that ended is
// told from a file that does not decompress or parse.
type storedIndex struct {
	io.ReadCloser
	err error
}

func (s *storedIndex) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// openMemberIndex opens a member's index for a path relative to dists/<suite>/ ("main/binary-amd64/Packages") as a plain stream; ok is
// false when the member has none, which is no failure. One that does not open as the compression its name says is a memberError.
func (x *Indexer) openMemberIndex(ctx context.Context, part memberInput, suite, base string) (*memberIndex, bool, error) {
	invalid := func(err error) error {
		return &memberError{reason: ReasonMemberInvalid, member: part.m.Name, detail: err.Error()}
	}
	if part.local != nil {
		if _, ok := part.local.Files[base+".gz"]; !ok {
			return nil, false, nil
		}
		rc, found, err := x.Local.Open(ctx, part.m.Ref, "dists/"+suite+"/"+base+".gz")
		if err != nil || !found {
			return nil, false, err
		}
		stored := &storedIndex{ReadCloser: rc}
		zr, err := gzip.NewReader(stored)
		if err != nil {
			_ = rc.Close()
			if stored.err != nil {
				return nil, false, fmt.Errorf("deb: the index of member %s: %w", part.m.Name, err)
			}
			return nil, false, invalid(fmt.Errorf("the index is not a gzip stream: %w", err))
		}
		return &memberIndex{Reader: untrusted.WithContext(ctx, untrusted.Limit(zr, maxIndexRead)), stored: stored}, true, nil
	}
	ref, ok := part.refs[base]
	if !ok {
		return nil, false, nil
	}
	unavailable := func(err error) error {
		return &memberError{reason: ReasonMemberUnavailable, member: part.m.Name, detail: err.Error()}
	}
	// The merge reads one index after the other, each as a stream once its digest is checked (Q-DEB-181).
	open, err := x.Remote.fetchIndex(ctx, part.up, part.rel, part.dir, ref)
	if err != nil {
		return nil, false, unavailable(err)
	}
	rc, err := open(ctx)
	if err != nil {
		return nil, false, unavailable(err)
	}
	stored := &storedIndex{ReadCloser: rc}
	r, err := decompress(ctx, ref.File, stored)
	if err != nil {
		_ = rc.Close()
		if untrusted.NoRoom(err) {
			return nil, false, err // it says nothing of the member: the build tries again
		}
		if stored.err != nil {
			return nil, false, unavailable(err)
		}
		return nil, false, invalid(err)
	}
	return &memberIndex{Reader: untrusted.WithContext(ctx, r), stored: stored}, true, nil
}

// mergeForm is the form a merged index has: a change of it raises the number, so that every suite is built once in the new form.
const mergeForm = 2

// fingerprintOf is the digest of what decides the merge of a suite: the form of a merged index, the configuration, the settings of its
// indexes, each remote member's delivery rules (R-DEB-036), for each member the generation or the release it merges (R-DEB-026) and the
// files it holds that its upstream's index dropped (R-DEB-025), and the state of each remote member's cache, which the cached-only index
// lists from (Q-DEB-148). A member without rules adds nothing, so a virtual repository none of whose members has rules keeps the fingerprint it had.
func fingerprintOf(vr VirtualRepo, suite string, members map[string]memberRecord, until *time.Time, signers []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "form %d\n%s\n%s\n%s\n%s\n%v\n", mergeForm, vr.Fingerprint, suite, strings.Join(vr.Components, ","), strings.Join(vr.Architectures, ","), vr.Settings)
	for _, m := range vr.Members {
		if fp := m.Delivery.Fingerprint(); fp != "" {
			fmt.Fprintf(h, "rules %s %s\n", m.Name, fp)
		}
	}
	keys := make([]string, 0, len(members))
	for k := range members {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		r := members[k]
		fmt.Fprintf(h, "%s|%s|%s|%d\n", k, r.Identity, r.Release, r.Generation)
		// A member that holds no dropped file adds nothing, so the fingerprint of a virtual repository that holds none stays as it was.
		for _, f := range r.Held {
			fmt.Fprintf(h, "held %s %s %s\n", k, f.SHA256, f.Path)
		}
		if r.Cache != "" {
			fmt.Fprintf(h, "cache %s %s\n", k, r.Cache)
		}
	}
	if until != nil {
		fmt.Fprintf(h, "until %d\n", until.Unix())
	}
	// A change of the keys re-signs: the signers are an input like the members (R-DEB-017).
	fmt.Fprintf(h, "signers %s\n", strings.Join(signers, ","))
	return hex.EncodeToString(h.Sum(nil))
}

// releaseText reads the release the engine holds for the directory: the InRelease, else the Release.
func (j *RemoteJobs) releaseText(ctx context.Context, up discover.Upstream, dir string, now time.Time) (*release.Release, error) {
	doc, found, err := up.Document(ctx, join(dir, rows.DocInRelease), "")
	if err != nil {
		return nil, err
	}
	if found {
		r, _, err := release.Signed(doc, nil, now)
		return r, err
	}
	doc, found, err = up.Document(ctx, join(dir, rows.DocRelease), "")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("no release document")
	}
	return release.Parse(doc)
}
