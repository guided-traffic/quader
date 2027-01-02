package bastionmain

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/netip"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The signs of a registration (R-BAS-9350): what only a Bastion that no longer behaves like one can cause. A sign is one row per
// registration and rule (bastion_sign), open until an administrator acknowledges it. Nothing hangs on a sign but its row, its audit
// events, its metric and its alert (Q-BAS-96560).

// SignKind says how sure a sign is.
type SignKind string

// The kinds of a sign.
const (
	// SignCertain is what no healthy Bastion causes, whatever its clients send; only an administrator closes it.
	SignCertain SignKind = "certain"
	// SignLikely is unusual for a Bastion and can have a harmless cause; it closes by itself after signQuiet too.
	SignLikely SignKind = "likely"
	// SignThrough is an attack that passes through the Bastion, whose clients can cause it; it closes like a likely one.
	SignThrough SignKind = "through"
)

// SignRule is what a sign stands for.
type SignRule string

// The rules. A new one is a constant here with its kind in signKinds; the table needs no step for it.
const (
	// SignForbiddenCall is a call that no Bastion makes.
	SignForbiddenCall SignRule = "forbidden_call"
	// SignTokenElsewhere is the Bastion token as an ordinary credential on a route of the main installation.
	SignTokenElsewhere SignRule = "token_elsewhere"
	// SignNoHandshake is work under a replica name that made no handshake.
	SignNoHandshake SignRule = "no_handshake"
	// SignSwitchedOff is use of what an administrator switched off.
	SignSwitchedOff SignRule = "switched_off"
	// SignOverLimits is taking more than the registration's limits allow, over all its replicas.
	SignOverLimits SignRule = "over_limits"
	// SignOverThroughput is being sent more than the registration's throughput allows, over all its replicas. The main installation counts
	// what it sent and cannot tell who caused it.
	SignOverThroughput SignRule = "over_throughput"
	// SignChecksRefused is asking mostly about credentials this installation does not know.
	SignChecksRefused SignRule = "checks_refused"
	// SignAddress is calling from an address the registration does not list while it lists one.
	SignAddress SignRule = "address"
	// SignNamesWalked is being asked through for many repositories the registration does not distribute, SignCredentialsTried for many
	// credentials that are refused. The main installation sees the forward and not who caused it.
	SignNamesWalked      SignRule = "names_walked"
	SignCredentialsTried SignRule = "credentials_tried"
)

// What of SignAddress: an address beside the listed ones, which go on calling, or one in their place.
const (
	AddressSecond = "second"
	AddressMoved  = "moved"
)

// signKinds are the rules with their kinds.
func signKinds() map[SignRule]SignKind {
	return map[SignRule]SignKind{
		SignForbiddenCall: SignCertain, SignTokenElsewhere: SignCertain, SignNoHandshake: SignCertain, SignSwitchedOff: SignCertain,
		SignOverLimits: SignLikely, SignChecksRefused: SignLikely, SignAddress: SignLikely,
		SignOverThroughput: SignThrough, SignNamesWalked: SignThrough, SignCredentialsTried: SignThrough,
	}
}

// SignRules are the rules, sorted.
func SignRules() []SignRule { return slices.Sorted(maps.Keys(signKinds())) }

// Kind is the rule's kind, "" for a value that is no rule.
func (r SignRule) Kind() SignKind { return signKinds()[r] }

// SignSeen is what a sign saw, as the row and the API hold it: it names no path, no package or repository and no credential. A rule sets
// its own members alone.
type SignSeen struct {
	// What, Family and Method are of a forbidden call: what of it no Bastion sends, the family of its path and its method. What is of an
	// address too: whether listed addresses go on calling beside it (AddressSecond, AddressMoved).
	What   string `json:"what,omitempty"`
	Family string `json:"family,omitempty"`
	Method string `json:"method,omitempty"`
	// Route is the pattern of the route the token was presented on.
	Route string `json:"route,omitempty"`
	// Switch is what was switched off.
	Switch string `json:"switch,omitempty"`
	// Calls counts the calls, Names the replica names, that together made the case.
	Calls int64 `json:"calls,omitempty"`
	Names int64 `json:"names,omitempty"`
	// Listed and Unlisted count the calls of a window from the addresses the registration lists and from any other.
	Listed   int64 `json:"listed,omitempty"`
	Unlisted int64 `json:"unlisted,omitempty"`
	// Checks counts all checks of a window, of which Value were about a credential this installation does not know.
	Checks int64 `json:"checks,omitempty"`
	// Measure is what was counted in a window against the registration's limits (measureTable), Value how much it came to, WindowSeconds the
	// window's length and From its start.
	Measure       string     `json:"measure,omitempty"`
	Value         int64      `json:"value,omitempty"`
	WindowSeconds int        `json:"windowSeconds,omitempty"`
	From          *time.Time `json:"from,omitempty"`
}

// SignExpected is what a Bastion does instead.
type SignExpected struct {
	// HandshakeWithinSeconds is how often a replica makes its handshake.
	HandshakeWithinSeconds int `json:"handshakeWithinSeconds,omitempty"`
	// Since is when it was switched off and WithinSeconds how long a Bastion may go on using it.
	Since         *time.Time `json:"since,omitempty"`
	WithinSeconds int        `json:"withinSeconds,omitempty"`
	// Figure is what the registration's limits allow in the window, PerSecond the configured figure it follows from where that is one a
	// second, and Threshold what opens the sign; they are in the unit of SignSeen.Value.
	Figure    int64 `json:"figure,omitempty"`
	PerSecond int64 `json:"perSecond,omitempty"`
	Threshold int64 `json:"threshold,omitempty"`
}

// Case is one occurrence of a rule.
type Case struct {
	// Bastion is the registration's name, BastionID its principal ID and TokenID the ID of the token the call carried.
	Bastion, BastionID, TokenID string
	Rule                        SignRule
	Seen                        SignSeen
	Expected                    SignExpected
	// Replica is the name the caller gave itself (the clipped Quader-Bastion-Replica) and Address where it called from; each may be empty.
	Replica string
	Address netip.Addr
	At      time.Time
	// Window is the start of the window of time a case stands for, zero for a rule that counts calls. The cases of one window are one,
	// whichever replica sees them and however often.
	Window time.Time
}

// replaces reports whether a sign of the rule shows a case of a window instead of the one it shows: of an address the newest, and of two
// that saw one window the one that saw a listed address go on; of every other rule the one that holds its figure most often.
func replaces(rule SignRule, c, shown SignSeen, expected, shownExpected SignExpected) bool {
	if rule != SignAddress {
		return multiple(c, expected) > multiple(shown, shownExpected)
	}
	switch {
	case c.From == nil || shown.From == nil:
		return c.From != nil
	case c.From.Equal(*shown.From):
		return c.What == AddressSecond && shown.What != AddressSecond
	}
	return c.From.After(*shown.From)
}

// multiple is how often a case holds its own figure, by which the cases of different measures compare.
func multiple(s SignSeen, e SignExpected) float64 {
	return float64(s.Value) / float64(max(e.Figure, 1))
}

// Sign is an open sign of a registration as the API shows it (Registration.Signs).
type Sign struct {
	Rule            SignRule
	Kind            SignKind
	FirstAt, LastAt time.Time
	Count           int64
	Seen            SignSeen
	Expected        SignExpected
	Replica         string
	Address         string
}

// signOf is a row as the API shows it.
func signOf(r q.BastionSignListRow) Sign {
	out := Sign{
		Rule: SignRule(r.Rule), Kind: SignKind(r.Kind), FirstAt: r.FirstAt.Time, LastAt: r.LastAt.Time, Count: r.Count, Replica: r.Replica,
		Address: r.Address,
	}
	_ = json.Unmarshal(r.Seen, &out.Seen)
	_ = json.Unmarshal(r.Expected, &out.Expected)
	return out
}

// Cases are the occurrences of one rule at one registration that are written together: Case is the one that is shown, Count how many
// there were, FirstAge and LastAge how long ago the first and the last were, and WindowAge how long ago the first one's window began, for
// a rule with windows. The ages are placed by the database's clock, so no
// replica's own clock reaches a row.
type Cases struct {
	Case
	Count             int64
	FirstAge, LastAge time.Duration
	WindowAge         time.Duration
}

// began is how long ago what the cases stand for began: their first window, or the last case of a rule without windows.
func (c Cases) began() time.Duration {
	if c.Window.IsZero() {
		return c.LastAge
	}
	return c.WindowAge
}

const (
	// signEventEvery is the least time between two events of a sign that goes on.
	signEventEvery = time.Hour
	// signQuiet closes a sign that is not certain once it was not seen for so long.
	signQuiet = 24 * time.Hour
	// foreignKeyViolation is the SQLSTATE of a sign of a registration that was deleted meanwhile.
	foreignKeyViolation = "23503"
)

// The reasons of bastion.sign.closed.
const (
	SignAcknowledged = "acknowledged"
	SignQuiet        = "quiet"
)

// SignDatabase is what [Signs] needs of the database; *postgres.DB implements it.
type SignDatabase interface {
	meta.Runner
	Reader
}

// Signs is the one writer of the table bastion_sign: every opening, continuation and closing is written with its audit event in one
// transaction.
type Signs struct {
	db  SignDatabase
	rec audit.Recorder
}

// NewSigns returns the signs over db.
func NewSigns(db SignDatabase, rec audit.Recorder) *Signs {
	if rec == nil {
		rec = audit.Nop{}
	}
	return &Signs{db: db, rec: rec}
}

// Raise writes cases of a rule. The first case of a rule, and the first one younger than the sign's closing, opens the sign; one
// older than the closing changes nothing; any other adds to the open sign, with one event an hour. Of a rule with windows the window's start
// is compared with the closing, a window the sign was seen in already is not counted again, and the sign shows the case that [replaces] what
// it shows. A registration deleted meanwhile is no error.
func (s *Signs) Raise(ctx context.Context, c Cases) error {
	kind := c.Rule.Kind()
	if kind == "" || c.Count < 1 {
		return errors.New("bastionmain: a sign needs a rule and a count")
	}
	seen, expected := string(mustJSON(c.Seen)), string(mustJSON(c.Expected))
	addr := ""
	if c.Address.IsValid() {
		addr = c.Address.Unmap().WithZone("").String()
	}
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		qs := principal.Queries(tx)
		opened, err := qs.BastionSignInsert(ctx, q.BastionSignInsertParams{
			BastionID: c.BastionID, Rule: string(c.Rule), Kind: string(kind), FirstAgeSecs: c.FirstAge.Seconds(), LastAgeSecs: c.LastAge.Seconds(),
			Count: c.Count, Seen: seen, Expected: expected, Replica: c.Replica, Address: addr,
		})
		if err != nil {
			return err
		}
		if len(opened) > 0 {
			return s.opened(ctx, tx, c, kind, addr, opened[0].Time)
		}
		rows, err := qs.BastionSignLock(ctx, q.BastionSignLockParams{
			AgeSecs: c.began().Seconds(), EventSecs: signEventEvery.Seconds(), BastionID: c.BastionID, Rule: string(c.Rule),
		})
		switch {
		case err != nil || len(rows) == 0 || !rows[0].Younger:
			return err // no row: the registration was deleted between the two statements
		case !rows[0].Open:
			first, err := qs.BastionSignReopen(ctx, q.BastionSignReopenParams{
				Kind: string(kind), FirstAgeSecs: c.FirstAge.Seconds(), LastAgeSecs: c.LastAge.Seconds(), Count: c.Count, Seen: seen,
				Expected: expected, Replica: c.Replica, Address: addr, BastionID: c.BastionID, Rule: string(c.Rule),
			})
			if err != nil {
				return err
			}
			return s.opened(ctx, tx, c, kind, addr, first.Time)
		}
		count, replace := c.adds(rows[0])
		added, err := qs.BastionSignAdd(ctx, q.BastionSignAddParams{
			Count: count, LastAgeSecs: c.LastAge.Seconds(), Replace: replace, Seen: seen, Expected: expected, Address: addr, EventDue: rows[0].EventDue,
			BastionID: c.BastionID, Rule: string(c.Rule),
		})
		if err != nil || !rows[0].EventDue {
			return err
		}
		return s.event(ctx, tx, audit.EventBastionSignContinued, c, addr, map[string]any{
			"rule": c.Rule, "count": added.SinceEvent, "lastAt": added.LastAt.Time.UTC(),
		})
	})
	if postgres.IsState(err, foreignKeyViolation) {
		return nil
	}
	return err
}

// adds says how many cases an open row gains and whether it shows these from now on.
func (c Cases) adds(row q.BastionSignLockRow) (count int64, replace bool) {
	if c.Window.IsZero() {
		return c.Count, false
	}
	var seen SignSeen
	var expected SignExpected
	_, _ = json.Unmarshal(row.Seen, &seen), json.Unmarshal(row.Expected, &expected)
	count = c.Count
	if row.SeenSince {
		count--
	}
	return count, replaces(c.Rule, c.Seen, seen, c.Expected, expected)
}

func (s *Signs) opened(ctx context.Context, tx meta.Tx, c Cases, kind SignKind, addr string, first time.Time) error {
	return s.event(ctx, tx, audit.EventBastionSignOpened, c, addr, map[string]any{
		"rule": c.Rule, "kind": kind, "seen": c.Seen, "expected": c.Expected, "replica": c.Replica, "address": addr, "firstAt": first.UTC(),
	})
}

// event writes an event of the registration's own doing.
func (s *Signs) event(ctx context.Context, tx meta.Tx, typ string, c Cases, addr string, details map[string]any) error {
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: typ, Outcome: audit.Success,
		Actor:   BastionActor(Recognition{BastionID: c.BastionID, Bastion: c.Bastion, TokenID: c.TokenID}),
		Source:  audit.Source{ClientAddr: addr},
		Subject: audit.Subject{Kind: "bastion", ID: c.BastionID, Name: c.Bastion}, Details: mustJSON(details),
	})
}

// Acknowledge closes the open sign of a rule on an administrator's word (R-BAS-9350). firstAt names the opening the administrator read; a
// sign that was closed and opened again since is a 409 and stays open. A sign that is closed already, or was never open, changes nothing; a
// registration or a rule that does not exist is a 404.
func (s *Signs) Acknowledge(ctx context.Context, c principal.Caller, name string, rule SignRule, firstAt time.Time) error {
	if rule.Kind() == "" {
		return principal.NotFound("The sign")
	}
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		qs := principal.Queries(tx)
		regs, err := lockRegistration(ctx, qs, name)
		if err != nil {
			return err
		}
		if len(regs) == 0 {
			return notFound()
		}
		var opened []time.Time
		wait := postgres.ChangeWait(postgres.WaitedForBastion, "A sign on the Bastion is being recorded or closed")
		err = wait.Take(ctx, func() error {
			rows, err := qs.BastionSignOpened(ctx, q.BastionSignOpenedParams{BastionID: regs[0].ID, Rule: string(rule)})
			for _, r := range rows {
				opened = append(opened, r.Time)
			}
			return err
		})
		if err != nil || len(opened) == 0 {
			return err
		}
		if !opened[0].Equal(firstAt) {
			return errs.E(errs.Conflict, errs.CodeSignReopened,
				"The open sign on the Bastion has another opening than firstAt names: it was closed and opened again since it was read, or firstAt was not sent as it was read. "+
					"Nothing was closed; read the registration again and send its firstAt unchanged.")
		}
		count, err := qs.BastionSignAcknowledge(ctx, q.BastionSignAcknowledgeParams{BastionID: regs[0].ID, Rule: string(rule)})
		if err != nil {
			return err
		}
		return s.closed(ctx, tx, c.Actor, c.Source, regs[0].ID, name, rule, count, opened[0], SignAcknowledged)
	})
	return principal.DBErr("bastion.sign.acknowledge", err)
}

// CloseQuiet closes the signs that are not certain and were not seen for signQuiet. Every replica runs it once an hour.
func (s *Signs) CloseQuiet(ctx context.Context) error {
	return s.db.InTx(ctx, func(tx meta.Tx) error {
		rows, err := principal.Queries(tx).BastionSignCloseQuiet(ctx, signQuiet.Seconds())
		if err != nil {
			return err
		}
		for _, r := range rows {
			actor := audit.Actor{Kind: "bastion", ID: r.BastionID, Name: r.Name}
			if err := s.closed(ctx, tx, actor, audit.Source{}, r.BastionID, r.Name, SignRule(r.Rule), r.Count, r.FirstAt.Time, SignQuiet); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Signs) closed(ctx context.Context, tx meta.Tx, by audit.Actor, src audit.Source, id, name string, rule SignRule, count int64, first time.Time, reason string) error {
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventBastionSignClosed, Outcome: audit.Success, Actor: by, Source: src,
		Subject: audit.Subject{Kind: "bastion", ID: id, Name: name},
		Details: mustJSON(map[string]any{"rule": rule, "firstAt": first.UTC(), "count": count, "reason": reason}),
	})
}
