package journal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
)

// Outcome is what a replay did with one entry (R-HA-054 "Replay run").
type Outcome string

// The outcomes.
const (
	// Applied: the recorded removal or reservation was applied.
	Applied Outcome = "applied"
	// AlreadyInEffect: the subject was already in the recorded state.
	AlreadyInEffect Outcome = "already in effect"
	// SubjectUnknown: the subject is missing from the restored database, or differs from what the entry names.
	SubjectUnknown Outcome = "subject unknown"
	// Skipped: the entry is not replayed: access granted after the point in time is not restored, an unknown event, a
	// format without a handler, an unreadable object.
	Skipped Outcome = "skipped"
	// Suspended: a narrowing on top of a broadening that the restored database lacks; replay failed closed.
	Suspended Outcome = "suspended"
)

// Result is the line printed for one entry.
type Result struct {
	ID      string  `json:"id"`
	Event   string  `json:"event"`
	Outcome Outcome `json:"outcome"`
	// Subject says what the entry was about, for display.
	Subject string `json:"subject,omitempty"`
	// Detail adds what an administrator needs: the journaled after-state of a suspended object or of one that keeps more
	// ([Result.KeepsMore]), the name of a version withheld.
	Detail json.RawMessage `json:"detail,omitempty"`
	// Also are the results of further objects the entry's replay changed, each printed as a line of its own with the
	// entry's ID and event: the later mappings of a tier that a replayed mapping disable suspends (R-CI-020, Q-CI-11).
	// [Summary.Add] records them as results of their own.
	Also []Result `json:"also,omitempty"`
	// Note is a warning the entry's replay raises beyond its outcome, for example a repository left above a limit. The replayer
	// prints it on a line of its own and lists it among the summary's warnings.
	Note string `json:"note,omitempty"`
}

// NoteKeepsMore is the note of an object that no run has to switch off any more and that an administrator has to look at before they
// switch it on.
const NoteKeepsMore = "It is switched off and still holds more than the journaled state. Compare the two before you switch it on."

// KeepsMore makes r the line of an object that is switched off already and still stores more than the journaled state: the note, and that
// state in the detail, as a suspension prints it. The entry of the line may be the first that says it: the object can be off in the
// backup, or switched off for an earlier entry.
func (r Result) KeepsMore(after json.RawMessage) Result {
	r.Note, r.Detail = NoteKeepsMore, after
	return r
}

// PrintsDetail reports whether the replay prints the detail of r: the journaled state somebody has to compare.
func (r Result) PrintsDetail() bool {
	return len(r.Detail) > 0 && (r.Outcome == Suspended || r.Note == NoteKeepsMore)
}

// Notifier records a change of a change area in the transaction that makes it. *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Env is what a handler may depend on.
type Env struct {
	// Now is the replay's clock.
	Now time.Time
	// RestoredTo is the point in time of the restore (the backup's snapshotAt, or t of a point-in-time restore).
	RestoredTo time.Time
	// Notifier writes the change-log rows of the areas a handler changed, so replicas that start afterwards (or a
	// replay run beside a running installation) see them. It may be nil: a restore holds no Valkey credentials and no
	// replica serves, so nothing is lost by leaving it out, and Notify then does nothing (R-AUTHZ-031).
	Notifier Notifier
	// StorageConnections are the ids of storage.connections of the configuration the restore or post-restore runs with. The replay
	// of a destruction of storage keys destroys nothing of a connection it names, and nothing at all when it is empty (Q-HA-417).
	StorageConnections []string
	// LocalAdministrator is auth.break_glass.username of that configuration, a name no user may hold: with a user under it a server
	// whose local administrator is switched on does not start, so the replay creates none.
	LocalAdministrator string
	// Content is the item store, composed with the storage hooks of every format, that the platform's handlers of artifact.deleted,
	// artifact.restored and the events that store a file withhold files and bring them back through (storage.md Q-STOR-792). The
	// restore and `quader admin post-restore` set it; a replay without it reports those entries skipped.
	Content Content
	// Survey is what the handler's own Survey returned; nil for a handler without one, and where the survey failed.
	Survey any
}

// Content is what the platform's replay of a removal, a restore and a stored file asks of the item store (storage.md R-STOR-022,
// Q-STOR-792): in the entry's transaction, Withhold moves the files a removal's entry names back into the trash, where the restored
// database holds them live with the entry's digests, through the removal path of the running system, so that each format's storage hook
// takes its versions and rows with them; Lift brings back from the trash what the restore's deletion holds; Stored brings back the file
// that was stored again after its deletion, for a format that journals what it stores (architecture.md Q-ARCH-1523). All are idempotent.
type Content interface {
	Withhold(ctx context.Context, tx meta.Tx, env Env, o Object) (Result, error)
	Lift(ctx context.Context, tx meta.Tx, env Env, o Object) (Result, error)
	Stored(ctx context.Context, tx meta.Tx, env Env, o Object) (Result, error)
}

// Notify forwards to the notifier; without one it does nothing. Env itself therefore satisfies the Notifier interfaces
// of the domain packages.
func (e Env) Notify(tx meta.Tx, area string, version int, payload any) error {
	if e.Notifier == nil {
		return nil
	}
	return e.Notifier.Notify(tx, area, version, payload)
}

// Handler replays the entries of one or more events. A domain registers one with [Register] in a file of its own.
//
// Apply runs in its own transaction on the restored database, as the owner credential, while no web or worker replica
// serves. It must be idempotent: a resumed restore replays again and expects AlreadyInEffect. It never grants access and
// never deletes content (R-HA-054). The writes a domain's own services make (change areas, audit events) are made through
// the same stores the running system uses, but it publishes no Valkey message: the restore holds no Valkey credentials
// (R-AUTHZ-031).
type Handler struct {
	// Events are the registry names of the events the handler replays.
	Events []string
	// Domain names the owner for the log: identity, authz, ci, exposure, npm, nuget, vuln.
	Domain string
	Apply  func(ctx context.Context, tx meta.Tx, env Env, o Object) (Result, error)
	// PartOf says which part of a group an entry is, for a domain whose act can be cut into several entries (Q-BAK-138); nil, or
	// false, for an entry that stands alone. The replayer holds a group's parts until it holds every place, then applies the group
	// once, in one transaction, with Object.Parts set. It verifies what it can of an entry, and one it does not answer for is applied
	// alone.
	PartOf func(o Object) (Part, bool)
	// Survey looks once over the handler's entries of the replay, in the replay's order, before the first entry of any handler is
	// applied, for a handler that decides by a later entry; its result is Env.Survey of every Apply. It gets the entries alone and
	// changes nothing. An Apply that finds no result takes the careful side.
	Survey func(entries []Object) any
	// Record says that the events' entries are records for a reader and take nothing away. A replay passes them over without a
	// transaction, a line or a count, and [CheckResult] hands them to the reader. Such a handler has no Apply.
	Record bool
}

// CheckResult is what a look at the journal before a replay found: what the replay would leave out, and the entries of the handlers
// that only record, in the replay's order. Every copy of an entry whose signed copies differ is among them.
type CheckResult struct {
	LeftOut []Unreadable
	Records []Object
}

var reg = struct {
	mu     sync.RWMutex
	by     map[string]Handler
	frozen bool
}{by: map[string]Handler{}}

// Register adds a handler. It panics on an event registered twice, a handler without events, one that has neither a function nor the
// mark Record or that has both, or a registration after [Freeze]: all are programming errors found at start-up.
func Register(h Handler) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if len(h.Events) == 0 || h.Domain == "" || (h.Apply == nil) != h.Record {
		panic("journal: Register needs a domain, events and either an Apply function or the mark Record")
	}
	if reg.frozen {
		panic(fmt.Sprintf("journal: Register(%s) after the registry was frozen", h.Domain))
	}
	for _, e := range h.Events {
		if _, dup := reg.by[e]; dup {
			panic(fmt.Sprintf("journal: event %q has two replay handlers", e))
		}
		reg.by[e] = h
	}
}

// Freeze ends registration; the composition root calls it before a command runs.
func Freeze() {
	reg.mu.Lock()
	reg.frozen = true
	reg.mu.Unlock()
}

// HandlerFor returns the handler of an event.
func HandlerFor(event string) (Handler, bool) {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	h, ok := reg.by[event]
	return h, ok
}

// Events lists the events that have a handler, sorted.
func Events() []string {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	out := make([]string, 0, len(reg.by))
	for e := range reg.by {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// Narrower is the comparator narrows(current, after) of R-HA-054's update rule, written by the page that owns the object
// (R-AUTHZ-031 for policies, memberships and repository settings; R-EP-020 for exposure rules; R-CI-020 for issuers and
// mappings). Narrows answers true only when after grants nothing that current does not, and false whenever it cannot tell.
// An emptied include list, for example, is unrestricted and never narrows. [ApplyUpdate] asks it in both directions, the
// after-state against the object's state and the object's state against the after-state, so it must answer false in either
// position for a state it cannot read or compare.
type Narrower[T any] interface {
	Narrows(current, after T) bool
}

// UpdateActions are the writes of an update entry: Apply sets the access-bearing fields to the journaled after-state
// (never identifying fields), Suspend takes the object to its most restrictive state and returns what to print so that an
// administrator can review and re-apply the after-state.
type UpdateActions struct {
	// Off says that the object is switched off already, for an object whose suspension is its switch: read from the row locked in the
	// entry's transaction, never from an earlier run. Rule 4 then has nothing left to do.
	Off     bool
	Apply   func() error
	Suspend func() (json.RawMessage, error)
}

// ApplyUpdate is the update rule of R-HA-054, shared by every domain that journals updates:
//
//  1. if cmp.Narrows(current, after), the access-bearing fields are set to the after-state: Applied;
//  2. otherwise, if the journaled before-state is contained in the after-state (cmp.Narrows(after, before): the change only
//     added access), the entry is Skipped, because access granted after the point in time is not restored;
//  3. otherwise, if the object grants nothing that the after-state does not (cmp.Narrows(after, current)), what the change took
//     away is gone already: AlreadyInEffect, and neither action runs. An entry replayed again after a later narrowing of the
//     same object, or one the restored database holds together with that later one, ends here. A comparator that takes an object
//     that is switched off for narrower says nothing of what the object stores: its handler compares that before it reports the
//     outcome. A trust anchor, a set of independent pieces, is cut by its own handler instead (signatures.md R-SIG-041);
//  4. otherwise the object is suspended: Suspended, with the after-state in the detail. One that is switched off already
//     ([UpdateActions.Off]) is AlreadyInEffect, and neither action runs: Suspended is the word of the run that switched it off.
//     Where such an object still stores more than the after-state, its handler says so ([Result.KeepsMore]).
//
// Rule 4 is a narrowing on top of a broadening that the restored database lacks; applying it to the older state could keep
// access the narrowing removed, so replay fails closed. The before-state only decides whether the entry is skipped. A caller
// that does more for an entry than its actions do it for Applied and Suspended alone: the other outcomes change nothing.
func ApplyUpdate[T any](cmp Narrower[T], current, before, after T, act UpdateActions) (Outcome, json.RawMessage, error) {
	switch {
	case cmp.Narrows(current, after):
		return Applied, nil, act.Apply()
	case cmp.Narrows(after, before):
		return Skipped, nil, nil
	case cmp.Narrows(after, current), act.Off:
		return AlreadyInEffect, nil, nil
	}
	detail, err := act.Suspend()
	return Suspended, detail, err
}

// Summary is the outcome of a replay.
type Summary struct {
	// From is where the replay started, before its margin: the earlier of ReplayOptions.RestoredTo and the newest audit event of the
	// restored database. FromDatabase says that it was the event, so that the restore point lies later than the database.
	From         time.Time `json:"from"`
	FromDatabase bool      `json:"fromDatabase,omitempty"`

	Counts  map[Outcome]int `json:"counts"`
	Results []Result        `json:"results"`
	// Warnings lists the entries that exist in more than one signed copy that differ, every one of which was replayed, and the notes
	// of the handlers.
	Warnings []string `json:"warnings,omitempty"`
	// Unreadable lists the objects that were not applied because they could not be read or did not authenticate ([ClosingWarning]).
	Unreadable []Unreadable `json:"unreadable,omitempty"`
	// NoAdminBinding is true when the replay left no admin role binding: the break-glass account is the way back in.
	NoAdminBinding bool `json:"noAdminBinding,omitempty"`
}

// Add counts and records a result.
func (s *Summary) Add(r Result) {
	if s.Counts == nil {
		s.Counts = map[Outcome]int{}
	}
	also := r.Also
	r.Also = nil
	s.Counts[r.Outcome]++
	s.Results = append(s.Results, r)
	for _, a := range also {
		s.Add(a)
	}
}

// ReplayOptions are the parameters of a replay.
type ReplayOptions struct {
	// RestoredTo is snapshotAt of a backup restore, or t of a point-in-time restore.
	RestoredTo time.Time
	// Margin is backup.revocation_journal.replay_margin: entries with at > RestoredTo - Margin are replayed.
	Margin time.Duration
	// Newest is the time of the newest audit event of the restored database, read by a caller that writes events of its own before the
	// replay or replays again after one that did not finish (Q-HA-158); a zero time says that it held none. Nil: the replayer reads it.
	Newest *time.Time
	// WithoutKeys are the key IDs of --without-journal-key: entries the key ring cannot authenticate because of one of these keys are
	// reported and left out instead of stopping the replay (Q-HA-589).
	WithoutKeys []string
	// Out receives one line per entry; nil prints nothing.
	Out io.Writer
}

// Replayer reads the journal and applies the handlers in order. The restore (R-BAK-024) and `quader admin post-restore`
// (R-HA-025) both run it; the implementation is internal/journal/replay's work package.
type Replayer interface {
	Replay(ctx context.Context, opts ReplayOptions) (*Summary, error)
}

// Line formats a result as the line a replay prints.
func (r Result) Line() string {
	// The subject is a name a user chose: it is quoted, as the event is, so a line break or a control character in it cannot forge a
	// line of the output.
	s := fmt.Sprintf("%q %s %s", r.Event, r.ID, r.Outcome)
	if r.Subject != "" {
		s = fmt.Sprintf("%q %q %s %s", r.Event, r.Subject, r.ID, r.Outcome)
	}
	return s
}

// Flat is the result followed by its further results (Also), each without further results: the results a replay prints
// for one entry, in order.
func (r Result) Flat() []Result {
	also := r.Also
	r.Also = nil
	out := []Result{r}
	for _, a := range also {
		out = append(out, a.Flat()...)
	}
	return out
}
