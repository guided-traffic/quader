package repository

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The shadowing check of a configuration change (R-REPO-048 "Configuration changes", Q-REPO-502). The check of a first publish
// runs in the virtual engine; a configuration change can make the same shadowing without a publish: a local repository added to a
// virtual repository with remote members, a remote member added or switched on beside a local one (a well-known repository of the
// project upstream too) or given another upstream address, a virtual repository switched on, the patterns of a virtual or local
// repository widened, a local member made a priority member in front of a remote one that is none, a virtual repository that serves more
// suites, components, architectures or paths of its remote members, a local repository whose exact claims join a virtual repository in
// which another repository's claim decided those names, and a claim removed or narrowed that kept a name to its repository, also by the delete of that repository (Q-REPO-530). The
// write computes, in its own transaction, the names of the local members that the change lets another member serve beside them or lets
// them serve in front of what served them; whether a remote member serves a name is asked outside every transaction (ShadowGuard), and
// the write then runs again with the answers. It goes through only with the caller's confirmation, and each confirmed name is audited.

// maxShadowRounds bounds the runs of a write: a run that finds a question the answers lack (a name another write added while the
// guard asked) asks again, and the last run asks nothing and counts what is open as unchecked. A question is asked once per change;
// no concurrent write refuses it.
const maxShadowRounds = 3

// shadowAskWait bounds the asking of one change, over all its rounds, from its first question: the wait Q-REPO-270 gives one fill of a
// remote's index. What a remote member was asked and did not answer by then is ShadowLate (Q-REPO-45760).
const shadowAskWait = 10 * time.Second

// MaxShadowPairs is the most (remote member, name) pairs one asking is about: the guard reads the stored state of no more, and a run of a
// batch keeps the questions of no more (shadowBatch.hold).
const MaxShadowPairs = 10000

// ShadowCandidate is a name a local member of a virtual repository holds and that a configuration change lets it serve in front
// of what served it before, or lets another member serve beside it.
type ShadowCandidate struct {
	Virtual, Local Repository
	// Name is the package name as the local repository holds it.
	Name string
	// Remotes are the remote members that the change makes resolve the name together with the local repository: the guard asks
	// whether each serves it.
	Remotes []Repository
	// ClaimedBy are the repositories whose claim decided the name in the virtual repository and no longer does: the local
	// repository's own, more specific claim outranks it, or it was removed or narrowed. No question to ask, the claim decided.
	ClaimedBy []qname.Repo
	// AsStored are the remote members by ID as they may be asked, whatever the format asks them for (Q-REPO-8370).
	AsStored map[int64]AskedAs
	// Scope is the scope a name server answers the name in: the settings of the virtual repository's format that say what it serves of its
	// remote members, as the change leaves them (Q-REPO-270, Q-REPO-205360).
	Scope string
	// Former are, of the remote members by ID that stood behind the local member before a change that widens the scope, the virtual repository
	// and its scope as they were: a name such a member served in the former scope was decided then.
	Former map[int64]FormerScope

	// change is the repository whose change the candidate is due to: the event's change.
	change qname.Repo
}

// FormerScope is a virtual repository as it was before a change that widens its scope, with that scope.
type FormerScope struct {
	Virtual Repository
	Scope   string
}

// AskedAs is a remote member as it may be asked: its stored row, switched on. Row is nil for one that is neither asked nor read, and
// Unasked then the answer of its names: ShadowUnsaved where what its requests are made from is not stored, ShadowUnchecked where it is
// disabled.
type AskedAs struct {
	Row     *Repository
	Unasked ShadowAnswer
}

// StoredAs is the remote member r of the candidate as it may be asked.
func (c ShadowCandidate) StoredAs(r Repository) AskedAs { return c.AsStored[r.NumericID()] }

// ShadowKey names one question of the guard: whether the remote member serves the name in the virtual repository. The virtual
// repository is named by its key, not its id: a create that rolled back to ask runs again under a new id (a sequence is not rolled
// back), and its answers must still be found. Version is the configuration version of the remote member as the candidate holds it: an
// answer decides only a candidate whose remote member holds the version the answer was asked under (Q-REPO-8380). Scope is the candidate's:
// an answer in one scope of the virtual repository decides no name in another. Former is the scope the remote member was asked in before a
// change that widens it, "" for none: what it served there is not asked about, so two such changes ask for themselves. Scope is no
// version, because the delete of a member is one more version of the virtual repository, and a batch-delete that refuses one key would
// ask about the names of the others again.
type ShadowKey struct {
	Virtual qname.Repo
	Scope   string
	Former  string
	Remote  int64
	Version int64
	Name    string
}

// Key is the key of the candidate's question to its remote member r, one of Remotes. It is the only place a key is built, so the guard,
// the look-up of an answer and the findings agree on it.
func (c ShadowCandidate) Key(r Repository) ShadowKey {
	return ShadowKey{Virtual: c.Virtual.Name, Scope: c.Scope, Former: c.Former[r.NumericID()].Scope, Remote: r.NumericID(), Version: r.Version, Name: c.Name}
}

// ShadowAnswer is the guard's answer to one question.
type ShadowAnswer uint8

// The answers. ShadowUnchecked is a remote member that could not be asked (an open circuit, a failed probe, a replica without the
// remote engine) or that the bound of the probes left unasked: it counts like a served name, so the change needs the
// confirmation. ShadowLate is an unchecked name whose remote member did not answer within the time of the asking, or asked for patience;
// ShadowUnread one that nothing got to in that time: Quader's own reading ended before it, or its probe was not started; ShadowUnsaved one
// whose remote member is not asked because the change itself changes what its upstream is asked with (Q-REPO-8370); ShadowFailed one whose
// remote member refused the request or gave an answer that could not be used, ShadowUnsettled one whose remote member's index a job had not
// read in that time, whatever the job met (Q-REPO-153600).
const (
	ShadowNotServed ShadowAnswer = iota + 1
	ShadowServed
	ShadowUnchecked
	ShadowLate
	ShadowUnread
	ShadowUnsaved
	ShadowFailed
	ShadowUnsettled
)

// ShadowGuard answers the questions of the candidates outside every transaction: the stored state of the remote members first,
// then a bounded number of probes (R-REPO-048 "Whether R serves n"). The asking ends at end: a question without an answer then is
// ShadowLate or ShadowUnread, never an error; only the end of ctx, the request's own, fails it. by is the caller of the change, whom the event
// of an index the asking has a remote store names. The virtual engine implements it.
type ShadowGuard interface {
	ShadowAnswers(ctx context.Context, by Caller, cands []ShadowCandidate, end time.Time) (map[ShadowKey]ShadowAnswer, error)
}

// BindShadowGuard binds the guard of the shadowing check of a configuration change once the virtual engine is built (it is wired
// after the repository area). Without one, every remote member counts as unchecked.
func (s *Service) BindShadowGuard(g ShadowGuard) {
	if g != nil {
		s.guard.Store(&g)
	}
}

// shadowAsk is the error of a run that found questions the answers lack: the transaction rolls back, the caller asks the guard
// outside it and runs the write again (Service.WithShadowing). It is no errs.Error, so an Idempotency-Key stores nothing for it.
type shadowAsk struct {
	parts []shadowPart
	// learn are the local repositories whose names the caller was not told, which Caller.Learn is asked about before that is final.
	learn []qname.Repo
	// cut says that the run had more questions than it kept (shadowBatch.hold).
	cut bool
}

// shadowPart is what one check asks: the only one of a write, or that of an entry of a batch. Each says for itself how its remote members
// may be asked, because two entries can hold one of them in two configuration versions.
type shadowPart struct {
	cands []ShadowCandidate
	// secrets are the remote members among them of which the run replaced or removed a stored credential or carried a value for one,
	// enabled those it switched on.
	secrets, enabled map[int64]bool
}

func (*shadowAsk) Error() string {
	return "repository: the shadowing check asks the remote members first"
}

// cands are the candidates of all parts, in the order of the checks.
func (a *shadowAsk) cands() []ShadowCandidate {
	var out []ShadowCandidate
	for _, p := range a.parts {
		out = append(out, p.cands...)
	}
	return out
}

// shadowBatch collects, in one run of a batch, what the shadowing checks of its entries need, so that the run evaluates every entry before
// anything is asked (R-REPO-014, R-REPO-048). A check that leaves something here lets its entry go on: the entries behind it see what they
// would see once it is answered. Whoever sets it on a caller (Caller.batch) MUST end the run with an error while it holds something, which
// rolls back all the run wrote: batchFailure.end, and BatchDeleteTx for its keys.
type shadowBatch struct {
	// each leaves the refusal of a change that is not confirmed to its entry: a batch-delete answers a result per key.
	each  bool
	parts []shadowPart
	// learn is shadowAsk.learn of all entries.
	learn []qname.Repo
	// cut is set once a question was left out for MaxShadowPairs.
	cut bool
	// entry is the entry that runs, unconfirmed the first refusal of a change that is not confirmed and at its entry.
	entry, at   int
	unconfirmed *errs.Error
}

// hold keeps what the check of the entry that runs asks. Every entry leaves its names here, so what is kept is bounded: a candidate that
// would make it more than MaxShadowPairs is left out, and those behind it. It has no answer then, so the next run asks about it, and the
// last lists it as unchecked and says why (shadowScope.cut). Something is always kept where something is left out, so the run asks.
func (b *shadowBatch) hold(part shadowPart) {
	pairs := 0
	for _, p := range b.parts {
		for _, cd := range p.cands {
			pairs += len(cd.Remotes)
		}
	}
	var kept []ShadowCandidate // a slice of its own, which leaves the others to the collector
	for _, cd := range part.cands {
		if pairs += len(cd.Remotes); pairs > MaxShadowPairs && len(b.parts)+len(kept) > 0 {
			b.cut = true
			break
		}
		kept = append(kept, cd)
	}
	if len(kept) > 0 {
		part.cands = kept
		b.parts = append(b.parts, part)
	}
}

// ask is the question of all entries together, nil where none has one.
func (b *shadowBatch) ask() error {
	if len(b.parts) == 0 && len(b.learn) == 0 {
		return nil
	}
	return &shadowAsk{parts: b.parts, learn: b.learn, cut: b.cut}
}

// keep keeps the refusal of the entry that runs, unless an entry before it left one: a caller confirms one change at a time (Q-REPO-575).
func (b *shadowBatch) keep(refusal *errs.Error) {
	if b.unconfirmed == nil {
		b.unconfirmed, b.at = refusal, b.entry
	}
}

// shadowSerial is the error of a run whose shadowing check has a routing to compare and that does not hold the lock of virtual
// membership: the transaction rolls back, and the write runs again with that lock as its first (Caller.serial, lockSerial). A write learns
// that it compares only under its repository's row, and nobody asks for the lock with a row in hand. As shadowAsk it is no errs.Error.
type shadowSerial struct{}

func (shadowSerial) Error() string {
	return "repository: the shadowing check compares the routing under the lock of virtual membership"
}

// runSerial runs one round of a configuration write, a second time with Caller.serial set when its shadowing check compares the routing.
// The rounds after it keep the mark. A run that has it holds the lock: another shadowSerial is a write that does not take it, and is
// returned.
func (c *Caller) runSerial(write func(Caller) error) error {
	err := write(*c)
	var serial shadowSerial
	if c.serial || !errors.As(err, &serial) {
		return err
	}
	c.serial = true
	return write(*c)
}

// WithShadowing runs a configuration write until it no longer asks the guard: a run whose shadowing check needs the answers of
// the remote members returns shadowAsk, the guard is asked here, outside every transaction, and the write runs again with the
// answers on its caller; a run that withholds a name asks Caller.Learn the same way, once. The asking of all rounds together ends at shadowAskEnd. A write that compares the routing without the lock of
// virtual membership runs again with it, which is no round and asks nobody (runSerial). The management API runs a create this way inside
// the transaction of its Idempotency-Key.
//
// A refusal for what the change reaches beyond its repository is recorded here, once, after the last run rolled back (RecordRefused).
func (s *Service) WithShadowing(ctx context.Context, c Caller, write func(Caller) error) error {
	err := s.untilAnswered(ctx, c, write)
	c.RecordRefused(ctx, err)
	return err
}

// untilAnswered are the runs of WithShadowing.
func (s *Service) untilAnswered(ctx context.Context, c Caller, write func(Caller) error) error {
	var end time.Time
	for round := 1; ; round++ {
		// The last round asks nothing: what is still open counts as unchecked, so a change that keeps meeting new names (other
		// writes beside it) is answered with them instead of being refused.
		c.shadowLast = round == maxShadowRounds
		err := c.runSerial(write)
		var ask *shadowAsk
		if !errors.As(err, &ask) {
			return err
		}
		if len(ask.learn) > 0 {
			c.Learn(ctx, ask.learn)
			c.learned = true
		}
		if len(ask.parts) == 0 {
			continue
		}
		if end.IsZero() {
			end = s.shadowAskEnd(ctx, time.Now())
		}
		if err := s.asStored(ctx, ask); err != nil {
			return err
		}
		answers, err := s.askGuard(ctx, c, ask.cands(), end)
		if err != nil {
			return err
		}
		c.shadowCut = ask.cut
		merged := make(map[ShadowKey]ShadowAnswer, len(c.shadow)+len(answers))
		for k, v := range c.shadow {
			merged[k] = v
		}
		for k, v := range answers {
			merged[k] = v
		}
		c.shadow = merged
	}
}

// asStored reads, after the write rolled back, how each remote member of the candidates may be asked (Q-REPO-8370). It reads the stored
// rows and not the routing the write saw before it: an entry of a batch sees what the entries before it wrote. A remote member that is
// stored disabled and asked, because the change enables it, is recorded for the fills the guard's name servers queue (allowCheckFills).
func (s *Service) asStored(ctx context.Context, ask *shadowAsk) error {
	if !slices.ContainsFunc(ask.parts, func(p shadowPart) bool {
		return slices.ContainsFunc(p.cands, func(c ShadowCandidate) bool { return len(c.Remotes) > 0 })
	}) {
		return nil
	}
	sr, err := readSnapshot(ctx, s.run)
	if err != nil {
		return err
	}
	stored, _ := buildSnapshot(sr, s.cat, s.log)
	fills := ask.askedAs(stored)
	ids := slices.Sorted(maps.Keys(fills))
	versions := make([]int64, len(ids))
	for i, id := range ids {
		versions[i] = fills[id]
	}
	return s.allowCheckFills(ctx, ids, versions)
}

// askedAs gives the candidates of each part their remote members as they may be asked, from the snapshot of what is stored, and returns the
// members that are asked while they are stored disabled, with their stored versions.
func (a *shadowAsk) askedAs(stored *snapshot) (fills map[int64]int64) {
	fills = map[int64]int64{}
	for _, p := range a.parts {
		as := map[int64]AskedAs{}
		for i := range p.cands {
			for _, r := range p.cands[i].Remotes {
				if _, done := as[r.rid]; done {
					continue
				}
				was, ok := stored.byID(r.rid)
				as[r.rid] = askedAsStored(was, r, ok && !p.secrets[r.rid], p.enabled[r.rid])
				if was.Disabled && as[r.rid].Row != nil {
					fills[r.rid] = was.Version
				}
			}
			p.cands[i].AsStored = as
		}
	}
	return fills
}

// askedAsStored is the stored row was of a remote member of a change, r after it, switched on. It is not asked where kept is false (no row
// is stored, or the change writes a credential of it) and where the change moves what else a request to the upstream is made from or its
// answer verified with: the section remote or the member of the format's settings. A row that is stored disabled is asked only where the
// change is what switches it on (enables): one that was disabled beside the change stays unasked, and has no settings to store first.
func askedAsStored(was, r Repository, kept, enables bool) AskedAs {
	switch {
	case !kept || !sameMember(was, r, "remote") || !sameMember(was, r, r.Format):
		return AskedAs{Unasked: ShadowUnsaved}
	case was.Disabled && !enables:
		return AskedAs{Unasked: ShadowUnchecked}
	}
	was.Disabled = false
	return AskedAs{Row: &was}
}

// sameMember reports whether the stored documents of two repositories hold the same JSON value in a member.
func sameMember(a, b Repository, member string) bool {
	var da, db map[string]any
	return json.Unmarshal(a.Config, &da) == nil && json.Unmarshal(b.Config, &db) == nil && reflect.DeepEqual(da[member], db[member])
}

// credentialReplacedKey keys, in a transaction, a repository of which a write replaced or removed a stored credential, or carried a value
// for one.
type credentialReplacedKey struct{ rid int64 }

// enabledKey keys, in a transaction, a remote repository that a write switched on.
type enabledKey struct{ rid int64 }

// createdKey keys, in a transaction, a remote repository that a write created.
type createdKey struct{ rid int64 }

// withCreated are the answers and, for each remote member that the write itself created, ShadowUnsaved: nothing it could be asked with is
// stored, and it has another ID in every run, so an answer of an earlier run would not be found (ShadowKey).
func withCreated(tx meta.Tx, cands []ShadowCandidate, answers map[ShadowKey]ShadowAnswer) map[ShadowKey]ShadowAnswer {
	created := map[ShadowKey]ShadowAnswer{}
	for _, cd := range cands {
		for _, r := range cd.Remotes {
			if tx.Value(createdKey{r.rid}) != nil {
				created[cd.Key(r)] = ShadowUnsaved
			}
		}
	}
	if len(created) == 0 {
		return answers
	}
	maps.Copy(created, answers) // holds none of the keys: the ID is of this run
	return created
}

// shadowAskEnd is when the asking of a change whose first question comes at now ends: after shadowAskWait, and at the latest when half
// the time left to the request has passed (Options.RequestCut), so that the write runs again and answers before the request is cut.
func (s *Service) shadowAskEnd(ctx context.Context, now time.Time) time.Time {
	end := now.Add(shadowAskWait)
	if s.requestCut == nil {
		return end
	}
	if cut, ok := s.requestCut(ctx); ok {
		if half := now.Add(cut.Sub(now) / 2); half.Before(end) {
			return half
		}
	}
	return end
}

// askGuard asks the bound guard until end; without one every question is unchecked.
func (s *Service) askGuard(ctx context.Context, by Caller, cands []ShadowCandidate, end time.Time) (map[ShadowKey]ShadowAnswer, error) {
	if g := s.guard.Load(); g != nil {
		return (*g).ShadowAnswers(ctx, by, cands, end)
	}
	out := map[ShadowKey]ShadowAnswer{}
	for _, c := range cands {
		for _, r := range c.Remotes {
			out[c.Key(r)] = ShadowUnchecked
		}
	}
	return out, nil
}

// shadowRelevant reports whether a write of a repository of class with these changed members can move the routing of a virtual
// repository: a virtual repository's members, pin rules, patterns or switch, or a member's patterns, switch or priority. member says
// whether a virtual repository lists the repository. A write of the product is not checked here: the reconcile has no confirmation
// to carry, the switch-on of a well-known repository runs the check around its writes (shadowSwitchOn), and another address of one is
// shadowBaseline's to see.
func shadowRelevant(c Caller, class Class, changes []string, member bool) bool {
	if c.product.on {
		return false
	}
	routing := []string{"includePatterns", "excludePatterns", "disabled"}
	if class == Virtual {
		routing = append(routing, "virtual")
	} else if !member {
		return false
	} else {
		routing = append(routing, "priorityMember")
	}
	return slices.ContainsFunc(changes, func(ch string) bool { return slices.Contains(routing, ch) })
}

// widerScope reports whether an update has a virtual repository serve more of its remote members than before: a list of its format's scope
// (catalog.Facts.NameScope) gains an entry, the defaults filled in. Another order, a list cut short and every other setting open no name.
func (s *Service) widerScope(cur, nd *Document) bool {
	e, known := s.cat.Lookup(nd.Format)
	m, member := formatMemberOf(nd.Format)
	return known && member && nd.Class == Virtual && e.ScopeOf(m.read(&nd.Settings)).Wider(e.ScopeOf(m.read(&cur.Settings)))
}

// shadowBase is the routing before a write that can move a virtual repository's routing: the snapshot the write's transaction saw
// before it, nil for a repository the write creates, and the claims before it for a write of claims (nil: the write keeps them).
type shadowBase struct {
	before *snapshot
	claims *claimIndex
	// apart is the remote member the write gives another upstream address, 0 for none: it counts as taking no part before the write, so
	// every name a local member serves in front of it is asked about, whatever decided the name before (Q-REPO-8380).
	apart int64
	// cause is the cause of an update's check.
	cause shadowCause
}

// shadowScope is what a write can move: the virtual repositories of the repositories it changed (each one that is virtual, and
// every one that lists one of them), with format every virtual repository of that format (a claim of scope global), and of their
// names those that names keeps (nil: every name).
type shadowScope struct {
	changed []int64
	format  string
	names   func(string) bool
	// cause is what the change is, for the sentence of its refusal.
	cause shadowCause
	// listed are the virtual repositories that listed a changed repository before the change and may no longer list it after (the
	// detach of a delete): the snapshot after the change no longer names them for it.
	listed []int64
	// cut says that names of the change have no answer because the batch had more questions than were asked (shadowBatch.hold).
	cut bool
}

// changedNames are the repositories the change is of, as the snapshot after it names them.
func (sc shadowScope) changedNames(after *snapshot) []qname.Repo {
	names := make([]qname.Repo, len(sc.changed))
	for i, id := range sc.changed {
		names[i] = after.nameOf(id)
	}
	return names
}

// shadowCause is the kind of change a shadowing check asks for.
type shadowCause uint8

// The causes: a configuration write, the switch-on of well-known repositories, a write of claims that removes or narrows one, the
// delete of a repository whose claims decided names, the delete of a virtual repository that others list, another upstream address of a
// remote member that the write does not enable.
const (
	causeConfig shadowCause = iota
	causeSwitchOn
	causeClaims
	causeDelete
	causeDeleteVirtual
	causeAddress
)

// shadowBaseline reads the routing before an update of a repository of class with these changed members; nil when the update
// cannot move a virtual repository's routing, does not have it serve more of its remote members (wider) and does not put another upstream
// behind its local members (readdressed: the update gives a remote that is on after it another address). A write of a well-known registry's
// address by a person is asked about as another remote's is; the address a release of Quader brings has nobody to ask (Q-REPO-8380). The routing is read
// under the lock of virtual membership (heldSerial), so another change that is compared has committed or waits.
func (s *Service) shadowBaseline(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, class Class, changes []string, id int64, wider, readdressed bool) (*shadowBase, error) {
	readdressed = readdressed && (!c.product.on || c.product.reason != ReasonCatalog)
	relevant := readdressed || wider && !c.product.on || shadowRelevant(c, class, changes, true)
	if relevant && class != Virtual {
		member, err := qs.RepositoryIsMember(ctx, id)
		if err != nil {
			return nil, err
		}
		relevant = member
	}
	if !relevant {
		return nil, nil
	}
	if err := heldSerial(tx); err != nil {
		return nil, err
	}
	snap, err := s.shadowSnapshot(ctx, qs)
	if err != nil {
		return nil, err
	}
	base := &shadowBase{before: snap}
	if readdressed {
		base.apart = id
		if !slices.Contains(changes, "disabled") { // the check of an update that enables the remote is due to the enabling
			base.cause = causeAddress
		}
	}
	return base, nil
}

// createBaseline is the baseline of a create: a virtual repository with members has no routing before it.
func createBaseline(c Caller, class Class, rel *virtualRel) *shadowBase {
	if rel == nil || len(rel.members) == 0 || !shadowRelevant(c, class, []string{"virtual"}, false) {
		return nil
	}
	return &shadowBase{}
}

// shadowAfter runs the check after the write when it has a baseline.
func (s *Service) shadowAfter(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, base *shadowBase, id int64) error {
	if base == nil {
		return nil
	}
	return s.checkShadowing(ctx, tx, qs, c, base, shadowScope{changed: []int64{id}, cause: base.cause})
}

// shadowSnapshot reads the snapshot the transaction sees.
func (s *Service) shadowSnapshot(ctx context.Context, qs *q.Queries) (*snapshot, error) {
	sr, err := readSnapshotRows(ctx, qs)
	if err != nil {
		return nil, err
	}
	snap, _ := buildSnapshot(sr, s.cat, s.log)
	return snap, nil
}

// checkShadowing is the shadowing check of a configuration write, in its transaction after the write: base is the routing the
// transaction saw before it, sc what the write can move. A run without the answers it needs returns shadowAsk; a change that
// shadows answers 409 shadowing_unconfirmed unless the caller confirmed it, and records repository.remote_package_shadowed for
// each name when it did. Before the confirmation is looked at, a change that shadows a name the caller is not told answers 403
// shadowing_withheld (Caller.Told, Q-REPO-15350). The check of an entry of a batch leaves these to the end of the batch's run (shadowBatch). The claims of a repository being deleted count as gone: the routing keeps them until the deletion job
// removes the row (Q-REPO-106), and the check decides on what serves the names from then on (Q-REPO-530).
func (s *Service) checkShadowing(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, base *shadowBase, sc shadowScope) error {
	after, err := s.shadowSnapshot(ctx, qs)
	if err != nil {
		return err
	}
	rows, err := qs.ListNamespaceClaims(ctx)
	if err != nil {
		return err
	}
	cands, err := s.shadowCandidates(ctx, qs, base, after, buildClaimIndex(rows, s.log).without(deletingIn(after)), sc)
	if err != nil || len(cands) == 0 {
		return err
	}
	answers := withCreated(tx, cands, c.shadow)
	ask := unanswered(cands, answers)
	if len(ask) > 0 && !c.shadowLast {
		part := shadowPart{
			cands:   ask,
			secrets: markedIn(tx, ask, func(rid int64) any { return credentialReplacedKey{rid} }),
			enabled: markedIn(tx, ask, func(rid int64) any { return enabledKey{rid} }),
		}
		if c.batch == nil {
			return &shadowAsk{parts: []shadowPart{part}}
		}
		c.batch.hold(part)
		return nil
	}
	findings := shadowFindings(cands, answers)
	if len(findings) == 0 {
		return nil
	}
	sc.cut = c.shadowCut && len(ask) > 0
	if ok, err := c.confirmsShadowing(ctx, cands, findings, sc, after); !ok {
		return err
	}
	return s.recordShadowed(ctx, tx, c, findings)
}

// confirmsShadowing reports whether the caller is told and has confirmed every finding of its change. Where it is not, err is what ends the
// check: the refusal, or what the run asks first; nil in a batch, which answers at the end of its run.
func (c Caller) confirmsShadowing(ctx context.Context, cands []ShadowCandidate, findings []*shadowFinding, sc shadowScope, after *snapshot) (bool, error) {
	if told, withheld := c.toldOf(ctx, findings); len(withheld) > 0 {
		return false, c.withhold(told, withheld, sc.changedNames(after))
	}
	shadowed, unchecked, why := shadowLists(findings)
	ok, next := confirmShadowing(c.ConfirmShadowing, cands, shadowed, unchecked)
	if ok {
		return true, nil
	}
	return false, c.refuseShadowing(shadowingUnconfirmed(sc, after, shadowed, unchecked, why, next))
}

// refuseShadowing answers refusal for the change, in a batch at the end of its run (shadowBatch).
func (c Caller) refuseShadowing(refusal *errs.Error) error {
	if c.batch == nil || c.batch.each {
		return refusal
	}
	c.batch.keep(refusal)
	return nil
}

// toldOf are the findings the caller is told, and the local repositories of the others, each once.
func (c Caller) toldOf(ctx context.Context, findings []*shadowFinding) (told []*shadowFinding, withheld []qname.Repo) {
	if c.Told == nil {
		return findings, nil
	}
	for _, f := range findings {
		switch {
		case c.Told(ctx, f.local.Name, f.name):
			told = append(told, f)
		case !slices.Contains(withheld, f.local.Name):
			withheld = append(withheld, f.local.Name)
		}
	}
	return told, withheld
}

// withhold ends the check of a change that shadows names of the local repositories withheld, which the caller is not told. What the caller
// may read is decided on the request's state of the grants, which may not hold a repository created since: the first run hands them out to
// Caller.Learn, and the next refuses the change, which is of the repositories changed, with the names that are told.
func (c Caller) withhold(told []*shadowFinding, withheld, changed []qname.Repo) error {
	if c.Learn == nil || c.learned || c.shadowLast {
		shadowed, unchecked, _ := shadowLists(told)
		return c.refuseShadowing(shadowingWithheld(changed, shadowed, unchecked))
	}
	if c.batch == nil {
		return &shadowAsk{learn: withheld}
	}
	c.batch.learn = append(c.batch.learn, withheld...)
	return nil
}

// shadowingWithheld is the refusal of a change that shadows a name the caller is not told: the names it is told, and neither a number of
// the others nor a confirmation, which would be made from them (confirmShadowing). Its cause is the change for the audit.
func shadowingWithheld(changed []qname.Repo, shadowed, unchecked []string) *errs.Error {
	of := make([]audit.Changed, len(changed))
	for i, name := range changed {
		of[i] = audit.OfRepository(name)
	}
	return errs.E(errs.Forbidden, errs.CodeShadowingWithheld, "The change would let other members answer for names that repositories you are "+
		"not shown hold, so you cannot confirm it. An Owner of their project or an administrator can make it. Nothing was stored.",
		errs.WithExtension("shadowed", shadowed), errs.WithExtension("unchecked", unchecked), errs.WithCause(audit.RefusedChange{Of: of}))
}

// unanswered are the candidates with a question the answers lack.
func unanswered(cands []ShadowCandidate, answers map[ShadowKey]ShadowAnswer) []ShadowCandidate {
	var out []ShadowCandidate
	for _, cd := range cands {
		if slices.ContainsFunc(cd.Remotes, func(r Repository) bool { _, ok := answers[cd.Key(r)]; return !ok }) {
			out = append(out, cd)
		}
	}
	return out
}

// markedIn are the remote members of the candidates that a write of the transaction marked under key: an entry of a batch asks about what
// the entries before it wrote as well.
func markedIn(tx meta.Tx, cands []ShadowCandidate, key func(rid int64) any) map[int64]bool {
	out := map[int64]bool{}
	for _, c := range cands {
		for _, r := range c.Remotes {
			out[r.rid] = tx.Value(key(r.rid)) != nil
		}
	}
	return out
}

// shadowCandidates lists the names the change lets a local member serve in front of what served them, or lets another member serve
// beside it: for each active virtual repository the change can move, each local member and each name it holds, the remote members
// that resolve the name together with it after the change and did not before, and the claims that decided it before and no longer
// do. A name the local member served before beside a remote member is no candidate for that member: that shadowing was decided
// before (by the check of its publish, or by an earlier change). A name the local member holds only as copies of an upstream's versions
// is no candidate for a remote member the copies hide nothing of (CopyHidesNothing), and one for a remote member they hid nothing of until
// the change (undecided).
func (s *Service) shadowCandidates(ctx context.Context, qs *q.Queries, base *shadowBase, after *snapshot, idx *claimIndex, sc shadowScope) ([]ShadowCandidate, error) {
	before, bidx := base.before, idx
	if base.claims != nil {
		bidx = base.claims
	}
	vs, via := shadowVirtuals(after, sc)
	held := map[int64][]q.ListHeldPackageNamesRow{}
	var out []ShadowCandidate
	for _, v := range vs {
		info, ok := s.cat.Lookup(v.Format)
		if !ok || !info.PinsAndClaims || !info.PackageNames || v.virt == nil || v.Disabled || v.Lifecycle != Active {
			continue
		}
		prev, scope := routedBefore(base, v.rid), scopeOf(info, v)
		former := formerScope(info, prev, scope)
		for _, l := range v.virt.members {
			if l.Class != Local || l.takesNoPart() {
				continue
			}
			names, ok := held[l.rid]
			if !ok {
				var err error
				if names, err = qs.ListHeldPackageNames(ctx, l.rid); err != nil {
					return nil, err
				}
				held[l.rid] = names
			}
			for _, n := range names {
				if sc.names != nil && !sc.names(n.Name) {
					continue
				}
				if cd, ok := s.candidate(idx, bidx, before, after, v, prev, former, l, n, info.VersionsFixed); ok {
					cd.change, cd.Scope = changeOf(cd, sc.changed, after.nameOf(via[v.rid])), scope.String()
					out = append(out, cd)
				}
			}
		}
	}
	return out, nil
}

// scopeOf is what the virtual repository v of the format serves of its remote members, as a name server reads it of the stored settings
// (ShadowCandidate.Scope).
func scopeOf(format catalog.Entry, v Repository) catalog.Scope {
	var doc map[string]json.RawMessage
	_ = json.Unmarshal(v.Config, &doc) //nolint:errcheck // a stored document decodes; of one that does not, no name server reads a setting either
	return format.ScopeOf(doc[v.Format])
}

// formerScope is prev with its scope where scope, the one after the change, serves more; nil where it does not and without a prev.
func formerScope(format catalog.Entry, prev *Repository, scope catalog.Scope) *FormerScope {
	if prev == nil {
		return nil
	}
	was := scopeOf(format, *prev)
	if !scope.Wider(was) {
		return nil
	}
	return &FormerScope{Virtual: *prev, Scope: was.String()}
}

// routedBefore is the virtual repository id as the snapshot before the change holds it, nil where it had no routing then: a create, and
// one that took no part. A virtual repository that is off is in no exposure set and no change of it asks, so it displaced nothing, and
// switching it on is checked as its creation with its members is (Q-REPO-8390). A remote member that the change gives another address is
// left out of it (shadowBase.apart).
func routedBefore(base *shadowBase, id int64) *Repository {
	if base.before == nil {
		return nil
	}
	b, ok := base.before.byID(id)
	if !ok || b.virt == nil || !b.TakesPart() {
		return nil
	}
	if base.apart != 0 {
		b = withoutMember(b, base.apart)
	}
	return &b
}

// shadowVirtuals lists the virtual repositories of sc once each, in order, with the changed repository that brought each in.
func shadowVirtuals(after *snapshot, sc shadowScope) ([]Repository, map[int64]int64) {
	var vs []Repository
	via := map[int64]int64{}
	add := func(v Repository, id int64) {
		if _, ok := via[v.rid]; !ok {
			via[v.rid] = id
			vs = append(vs, v)
		}
	}
	for _, id := range sc.changed {
		if r, ok := after.byID(id); ok && r.Class == Virtual {
			add(r, id)
		}
		for _, v := range after.containing[id] {
			add(v, id)
		}
	}
	for _, vid := range sc.listed {
		if v, ok := after.byID(vid); ok && v.Class == Virtual && len(sc.changed) > 0 {
			add(v, sc.changed[0])
		}
	}
	if sc.format != "" && len(sc.changed) > 0 {
		for _, r := range after.list {
			if r.Class == Virtual && r.Format == sc.format {
				add(r, sc.changed[0])
			}
		}
	}
	return vs, via
}

// changeOf is the repository whose change a candidate is due to: a changed remote member it asks about (one of the well-known
// repositories one switch turned on), else the changed repository that brought its virtual repository in.
func changeOf(cd ShadowCandidate, changed []int64, via qname.Repo) qname.Repo {
	for _, r := range cd.Remotes {
		if slices.Contains(changed, r.rid) {
			return r.Name
		}
	}
	return via
}

// candidate decides one name of a local member l of v; prev is v as it was before the change, nil for one that did not take part,
// and bidx the claims before the change. What l serves the name in front of is what v would resolve it from without l
// (displaced): the remote members, and the repositories whose claim decides it. A name l served before keeps out what l displaced
// then, and adds the remote members that serve it beside l now and did not then (a claim that kept them out was removed or
// narrowed), and for a name l holds only as copies those the copies hid nothing of then (undecided). A name l did not serve before adds
// the repositories whose claim decided it then and no longer does. Where the change widens the scope of v (former), the
// remote members displaced then stay, with the scope they were asked in: they may serve the name in what is new.
// fixed is the format's catalog.Facts.VersionsFixed, for a name l holds only as copies (withoutCopied).
func (s *Service) candidate(idx, bidx *claimIndex, before, after *snapshot, v Repository, prev *Repository, former *FormerScope, l Repository, held q.ListHeldPackageNamesRow, fixed bool,
) (ShadowCandidate, bool) {
	n := held.Name
	var formers map[int64]FormerScope
	now := routeOf(s.cat, idx, false, after.nameOf, v, RouteRequest{Name: n})
	if !serves(now, l.rid) {
		return ShadowCandidate{}, false
	}
	remotes, claimants := s.displaced(idx, after, v, l, n, now)
	if prev != nil {
		was := routeOf(s.cat, bidx, false, before.nameOf, *prev, RouteRequest{Name: n})
		if serves(was, l.rid) {
			wasRemotes, wasClaimants := s.displaced(bidx, before, *prev, l, n, was)
			remotes = slices.DeleteFunc(remotes, func(r Repository) bool {
				if !held.Own && undecided(was, l.rid, r.rid, fixed) {
					return false
				}
				if former == nil || !hasRepo(wasRemotes, r.rid) {
					return hasRepo(wasRemotes, r.rid)
				}
				if formers == nil {
					formers = map[int64]FormerScope{}
				}
				formers[r.rid] = *former
				return false
			})
			claimants = slices.DeleteFunc(claimants, func(c qname.Repo) bool { return slices.Contains(wasClaimants, c) })
			remotes = append(remotes, joined(now, was, remotes)...)
		} else {
			claimants = append(claimants, claimsLost(now, was, l.Name, claimants)...)
		}
	}
	cd := ShadowCandidate{Virtual: v, Local: l, Name: n, Remotes: remotes, Former: formers, ClaimedBy: claimants}
	if !held.Own {
		cd = cd.withoutCopied(now, fixed)
	}
	return cd, len(cd.Remotes) > 0 || len(cd.ClaimedBy) > 0
}

// withoutCopied is the candidate of a name its local member holds only as copies of an upstream's versions, without the remote members
// those copies hide nothing of: a remote member that serves the name beside them in the route now, by CopyHidesNothing. One that the
// local member's own claim leaves out stays, since its other versions are hidden, and so does a claim that decided the name.
func (c ShadowCandidate) withoutCopied(now Route, fixed bool) ShadowCandidate {
	c.Remotes = slices.DeleteFunc(c.Remotes, func(r Repository) bool {
		if !serves(now, r.rid) || !CopyHidesNothing(fixed, c.Local, r) {
			return false
		}
		delete(c.Former, r.rid)
		return true
	})
	return c
}

// undecided reports whether nothing was decided, in the route before a change, of a name that local holds only as copies beside remote: both
// took part in it and the copies hid nothing of the remote member, so nobody was asked about it.
func undecided(was Route, local, remote int64, fixed bool) bool {
	l, lok := memberOf(was, local)
	r, rok := memberOf(was, remote)
	return lok && rok && CopyHidesNothing(fixed, l, r)
}

// memberOf is the member of the id as a route holds it.
func memberOf(r Route, id int64) (Repository, bool) {
	if i := slices.IndexFunc(r.Members, func(m Repository) bool { return m.rid == id }); i >= 0 {
		return r.Members[i], true
	}
	return Repository{}, false
}

// CopyHidesNothing reports whether the copies of an upstream's versions that local holds under their names and numbers leave the clients
// of a virtual repository over local and remote everything remote serves (R-REPO-048, Q-REPO-233980). fixed is the format's
// catalog.Facts.VersionsFixed, false where it declares nothing. Beside a priority member a remote that is none adds no version
// (R-REPO-022), so copies in such a local repository do hide the remote's others.
func CopyHidesNothing(fixed bool, local, remote Repository) bool {
	return fixed && (remote.PriorityMember || !local.PriorityMember)
}

// joined are the remote members that serve a name beside the local member now and did not before, besides those already listed:
// a claim of the local member that kept them out was removed or narrowed.
func joined(now, was Route, listed []Repository) []Repository {
	var out []Repository
	for _, m := range now.Members {
		if m.Class == Remote && !hasRepo(was.Members, m.rid) && !hasRepo(listed, m.rid) {
			out = append(out, m)
		}
	}
	return out
}

// claimsLost are the repositories other than l whose claim decided a name before and no longer does, besides those already
// listed: the claim was removed or narrowed, or another claim outranks it now.
func claimsLost(now, was Route, l qname.Repo, listed []qname.Repo) []qname.Repo {
	var out []qname.Repo
	still := now.claimants()
	for _, c := range was.claimants() {
		if c != l && !slices.Contains(still, c) && !slices.Contains(listed, c) {
			out = append(out, c)
		}
	}
	return out
}

// hasRepo reports whether the list holds the repository of the id.
func hasRepo(rs []Repository, id int64) bool {
	return slices.ContainsFunc(rs, func(r Repository) bool { return r.rid == id })
}

// serves reports whether the member takes part in a route.
func serves(r Route, id int64) bool {
	return r.Admitted && slices.ContainsFunc(r.Members, func(m Repository) bool { return m.rid == id })
}

// displaced is what v would resolve the name from without its member l, and does not with it: the remote members of that route,
// which a local member's version comes before (R-REPO-019 step 6) or which l's own claim leaves out, and the repositories whose
// claim decided it there and not in now. A claim of l that is in effect without it (scope global) keeps the remote members out
// either way, so they are not displaced.
func (s *Service) displaced(idx *claimIndex, snap *snapshot, v, l Repository, n string, now Route) ([]Repository, []qname.Repo) {
	alone := routeOf(s.cat, idx, false, snap.nameOf, withoutMember(v, l.rid), RouteRequest{Name: n})
	var remotes []Repository
	for _, m := range alone.Members {
		if m.Class == Remote {
			remotes = append(remotes, m)
		}
	}
	var claimants []qname.Repo
	still := now.claimants()
	for _, c := range alone.claimants() {
		if c != l.Name && !slices.Contains(still, c) {
			claimants = append(claimants, c)
		}
	}
	return remotes, claimants
}

// withoutMember is v as if id were not its member: its claims of scope members are no longer in effect there.
func withoutMember(v Repository, id int64) Repository {
	st := *v.virt
	st.members = slices.DeleteFunc(slices.Clone(st.members), func(m Repository) bool { return m.rid == id })
	st.memberIDs = make(map[int64]bool, len(v.virt.memberIDs))
	for k, ok := range v.virt.memberIDs {
		if k != id {
			st.memberIDs[k] = ok
		}
	}
	v.virt = &st
	return v
}

// shadowFinding is what a confirmed change records for a name of a local repository: the pairs in which it shadows.
type shadowFinding struct {
	local     Repository
	name      string
	change    qname.Repo
	served    []shadowPair
	unchecked []shadowPair
	claimedBy []shadowPair
	// why are the answers of the unchecked pairs, but for ShadowUnchecked, which gives no reason.
	why map[ShadowAnswer]bool
}

type shadowPair struct{ virtual, other qname.Repo }

// uncheckedWhy is why names of a change are unchecked, where the refusal says it: how many have a remote member with each of the answers
// ShadowLate, ShadowFailed, ShadowUnsettled, ShadowUnsaved and ShadowUnread.
type uncheckedWhy map[ShadowAnswer]int

// shadowFindings groups the candidates the answers make shadow by local repository and name, in the order of the candidates.
func shadowFindings(cands []ShadowCandidate, answers map[ShadowKey]ShadowAnswer) []*shadowFinding {
	type key struct {
		local int64
		name  string
	}
	var out []*shadowFinding
	at := map[key]*shadowFinding{}
	get := func(cd ShadowCandidate) *shadowFinding {
		k := key{cd.Local.rid, cd.Name}
		f, ok := at[k]
		if !ok {
			f = &shadowFinding{local: cd.Local, name: cd.Name, change: cd.change, why: map[ShadowAnswer]bool{}}
			at[k] = f
			out = append(out, f)
		}
		return f
	}
	for _, cd := range cands {
		for _, r := range cd.Remotes {
			// A question the answers lack (a name published while the guard asked) is unchecked: it is confirmed like a served one.
			answer, ok := answers[cd.Key(r)]
			if !ok {
				answer = ShadowUnchecked
			}
			switch answer {
			case ShadowServed:
				f := get(cd)
				f.served = append(f.served, shadowPair{cd.Virtual.Name, r.Name})
			case ShadowUnchecked, ShadowLate, ShadowUnread, ShadowUnsaved, ShadowFailed, ShadowUnsettled:
				f := get(cd)
				f.unchecked = append(f.unchecked, shadowPair{cd.Virtual.Name, r.Name})
				if answer != ShadowUnchecked {
					f.why[answer] = true
				}
			}
		}
		for _, o := range cd.ClaimedBy {
			f := get(cd)
			f.claimedBy = append(f.claimedBy, shadowPair{cd.Virtual.Name, o})
		}
	}
	return out
}

// shadowLists are the names a change shadows and the names whose remote members could not be asked, each sorted and without
// repeats, with the reasons of the second. A name counts as shadowed when one pair serves it or a claim it outranks decides it, else as
// unchecked.
func shadowLists(findings []*shadowFinding) (shadowed, unchecked []string, why uncheckedWhy) {
	isShadowed, isUnchecked, because := map[string]bool{}, map[string]bool{}, map[ShadowAnswer]map[string]bool{}
	for _, f := range findings {
		if len(f.served) > 0 || len(f.claimedBy) > 0 {
			isShadowed[f.name] = true
		}
	}
	for _, f := range findings {
		if !isShadowed[f.name] && len(f.unchecked) > 0 {
			isUnchecked[f.name] = true
			for answer := range f.why {
				if because[answer] == nil {
					because[answer] = map[string]bool{}
				}
				because[answer][f.name] = true
			}
		}
	}
	why = uncheckedWhy{}
	for answer, names := range because {
		why[answer] = len(names)
	}
	list := func(set map[string]bool) []string {
		out := make([]string, 0, len(set))
		for n := range set {
			out = append(out, n)
		}
		sort.Strings(out)
		return out
	}
	return list(isShadowed), list(isUnchecked), why
}

// shadowingUnconfirmed is the refusal of a change that shadows, sent without a confirmation that covers it: every name that would be
// shadowed and every name whose remote members could not be asked (the bounds of ShadowGuard leave the rest unchecked, never
// unlisted), how many of those have a remote member that did not answer in time, that failed, whose index was not read in time or that was
// not asked, and the confirmation that covers the names (confirmShadowing). Where names are among them that nothing got to in time, it says so and offers no other try,
// where a batch had more names than were asked about, that a smaller one may have them checked, and where unsaved names are, what to store
// first (Q-REPO-8370); the sentence of another address says that itself (Q-REPO-8380).
// Its sentence says what answers for the names instead, by the cause of the change; it names no remote member but the well-known repositories the caller switches on, which the request names itself.
func shadowingUnconfirmed(sc shadowScope, after *snapshot, shadowed, unchecked []string, why uncheckedWhy, confirmation string) *errs.Error {
	detail := shadowSentence(sc, after)
	if why[ShadowLate] > 0 {
		detail += " A remote member did not answer in time for some of the names that are not checked; the change sent again in a moment, " +
			"without the confirmation, may check them."
	}
	if why[ShadowFailed] > 0 {
		detail += " A remote member refused the request, or its answer could not be used, for some of the names that are not checked; sending " +
			"the change again does not help, the connection test of the remote members says why."
	}
	if why[ShadowUnsettled] > 0 {
		detail += " A remote member gave no usable answer in time for some of the names that are not checked."
	}
	if why[ShadowUnread] > 0 {
		detail += " Quader did not get to all of the names in the time a change has for them; those it did not reach are listed as not checked, " +
			"and the change can be confirmed with them."
	}
	if why[ShadowUnsaved] > 0 && sc.cause != causeAddress {
		detail += " Some of the names that are not checked belong to a remote member that was not asked: this change creates it, changes its " +
			"upstream settings or writes a credential value for it, and an upstream is asked with stored settings alone. Store those settings " +
			"first, a new remote repository by creating it alone, then send the rest of the change again without them, a stored credential " +
			`value as {"set": true}.`
	}
	if sc.cut {
		detail += " The batch has more names to check than one request asks about; those left over are listed as not checked. Sent in smaller " +
			"batches, the changes may have them checked."
	}
	return errs.E(errs.Conflict, errs.CodeShadowingUnconfirmed, detail,
		errs.WithExtension("shadowed", shadowed), errs.WithExtension("unchecked", unchecked), errs.WithExtension("uncheckedLate", why[ShadowLate]),
		errs.WithExtension("uncheckedFailed", why[ShadowFailed]), errs.WithExtension("uncheckedUnsettled", why[ShadowUnsettled]),
		errs.WithExtension("uncheckedUnsaved", why[ShadowUnsaved]), errs.WithExtension("confirmation", confirmation))
}

// shadowSentence is the detail of the refusal by the change's cause: local packages before what a remote member or a claim serves (a
// configuration change, whatever it is), the switched-on registries beside the local packages, the virtual repository's other members where
// the claim, or the claims of the repository deleted, kept the names to its repository, or the local packages in front of an upstream that
// was not asked (another address of a remote member).
func shadowSentence(sc shadowScope, after *snapshot) string {
	const resend = " Nothing was stored; send the request again with confirmShadowing set to the confirmation of this answer to make it."
	switch sc.cause {
	case causeSwitchOn:
		names := make([]string, 0, len(sc.changed))
		for _, id := range sc.changed {
			names = append(names, after.nameOf(id).String())
		}
		them := "it answer for those names, in every virtual repository that lists it"
		if len(names) > 1 {
			them = "them answer for those names, in every virtual repository that lists one of them"
		}
		return "Switching on " + strings.Join(names, ", ") + " would let " + them + ", beside the local packages clients receive today." +
			resend
	case causeClaims:
		return "Removing or narrowing the claim would let the other members of the virtual repositories answer for those names, which " +
			"the claim kept to this repository until now." + resend
	case causeDelete:
		return "Deleting the repository would let the other members of the virtual repositories answer for those names, which its " +
			"claims kept to it until now." + resend
	case causeDeleteVirtual:
		return "Deleting the virtual repository would let the other members of the virtual repositories that list it answer for those " +
			"names in place of its members." + resend
	case causeAddress:
		return "The change gives " + after.nameOf(sc.changed[0]).String() + " another upstream address. Local packages answer for those names " +
			"in front of it in the virtual repositories that list it, and the new upstream was not asked whether it serves them: an upstream is " +
			"asked with stored settings alone. To have the names asked about first, disable the repository, store the address, then enable it: " +
			"the enabling asks with the stored address." + resend
	default:
		return "The change would let local packages answer for those names in a virtual repository, before what a remote member serves " +
			"or another repository claims." + resend
	}
}

// recordShadowed records repository.remote_package_shadowed for each confirmed name, in the transaction of the change: the
// local repository is the event's repository, change the repository whose configuration or claims the caller changed.
func (s *Service) recordShadowed(ctx context.Context, tx meta.Tx, c Caller, findings []*shadowFinding) error {
	pairs := func(ps []shadowPair, other string) []map[string]string {
		out := make([]map[string]string, len(ps))
		for i, p := range ps {
			out[i] = map[string]string{"virtual": p.virtual.String(), other: p.other.String()}
		}
		return out
	}
	for _, f := range findings {
		d := map[string]any{"package": f.name, "exposure": pairs(f.served, "remote"), "change": f.change.String()}
		if len(f.unchecked) > 0 {
			d["unchecked"] = pairs(f.unchecked, "remote")
		}
		if len(f.claimedBy) > 0 {
			d["claimedBy"] = pairs(f.claimedBy, "repository")
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return err
		}
		repo := f.local.Name.String()
		if err := s.rec.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventRepositoryRemotePackageShadowed, Actor: c.Actor, Outcome: audit.Success, Source: c.Source,
			Subject:    audit.Subject{Kind: "package", Name: repo + "/" + f.name},
			Repository: repo, Path: f.name, Project: f.local.Name.Project, Details: raw,
		}); err != nil {
			return err
		}
	}
	return nil
}
