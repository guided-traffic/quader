// Package triage changes the status of findings (R-VULN-013): the transitions of R-VULN-012 (vuln.CheckTransition), the history
// row, the audit event vulnerability.finding.status_changed with the block the change sets or lifts under the repository's
// current policy, and, for a block that is set, the journal entry of the revocation journal (R-OPS-014, R-BAS-015).
//
// The package decides nothing about who may triage: the capability is checked by the API's authorization step and the read on
// the finding is the scope the caller passes in, which narrows every statement (R-VULN-019). A finding outside the scope does
// not exist for the caller (404).
package triage

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// MaxBulk is the number of findings one set-status request changes (R-VULN-013).
const MaxBulk = 500

// MaxComment is the longest comment, in characters.
const MaxComment = 4000

// MaxDismissal is how far ahead the end of a dismissal may lie (R-VULN-031).
const MaxDismissal = 365 * 24 * time.Hour

// clockSkew is how far a browser's clock may run ahead of the server's: the dialog counts a term of 365 days from its own clock.
const clockSkew = 5 * time.Minute

// Options configure [New].
type Options struct {
	Store        *store.API
	Repositories repository.Reader
	Recorder     audit.Recorder
	// Enabled and Enforcement are vulnerabilities.enabled and vulnerabilities.enforcement: with the repository's member they
	// give the policy under which a change sets or lifts a block.
	Enabled     bool
	Enforcement vuln.Enforcement
	// FindingsChanged is told, in the transaction of a change, of the repository whose finding changed, so that the signal
	// vuln_findings is published after the commit (R-VULN-054); nil tells nobody.
	FindingsChanged func(tx meta.Tx, repoID int64)
	// Runner opens the transactions of the end of dismissals (R-VULN-031); a change through Apply runs in the caller's.
	Runner meta.Runner
	// Now is the clock the end of a dismissal is checked against; nil is time.Now.
	Now func() time.Time
}

// Service changes the status of findings.
type Service struct{ o Options }

// New returns the service.
func New(o Options) (*Service, error) {
	if o.Store == nil || o.Repositories == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vuln triage: the store and the repository snapshot are required")
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Service{o: o}, nil
}

// Actor is who changes the findings and from where.
type Actor struct {
	// ID is the principal's ID, "" for none (the break-glass session has no table row).
	ID     string
	Audit  audit.Actor
	Source audit.Source
}

// Request is a requested change. A member that is not sent leaves the finding's value as it is.
type Request struct {
	// Status is the new status; "" keeps the finding's.
	Status vuln.Status
	// DismissalReason is required with the status dismissed (sent now or already stored) and refused otherwise.
	DismissalReason string
	HasReason       bool
	// Comment is at most 4,000 characters; an empty comment clears it.
	Comment    string
	HasComment bool
	// DismissedUntil is the end of a dismissal (R-VULN-031), nil for none: a future time at most MaxDismissal ahead, with the
	// status dismissed only. HasUntil says it was sent; a dismissal that does not send it keeps a dismissed finding's end and
	// gives any other finding none.
	DismissedUntil *time.Time
	HasUntil       bool
}

// Outcome is the result of one finding of a change.
type Outcome string

// The outcomes.
const (
	Changed   Outcome = "changed"
	Unchanged Outcome = "unchanged"
	Failed    Outcome = "failed"
)

// Result is what happened to one id.
type Result struct {
	ID      string
	Outcome Outcome
	// Status is the HTTP status of the id: 200 for changed and unchanged, 404 for an id the caller cannot read, 409 for a
	// refused transition.
	Status int
	// Code is the problem code of a failure.
	Code string
	// Err is the failure as the error of a single change (PATCH), nil for a success.
	Err error
	// Revision is the finding's revision after the change.
	Revision int64
}

// Validate checks the parts of a request that do not depend on the finding: the status is one a person sets (R-VULN-012:
// resolved is quader's, 422 status_not_settable), the comment's length, a dismissal reason that is a reason, and an end of a
// dismissal that goes with the status dismissed, lies ahead of now and at most MaxDismissal ahead (R-VULN-031).
func (r Request) Validate(requireStatus bool, now time.Time) error {
	if r.Status == "" {
		if requireStatus {
			return refused(errs.Required("/status", "The status is required."))
		}
	} else if err := vuln.CheckTransition(vuln.StatusConfirmed, r.Status); err != nil {
		// From a confirmed finding the rules refuse only a status that is no status and resolved, which is quader's to set.
		return err
	}
	if r.HasComment && utf8.RuneCountInString(r.Comment) > MaxComment {
		return invalid(errs.AtMost("/comment", 4000, errs.UnitCharacters))
	}
	if r.HasReason && r.DismissalReason != "" && !vuln.DismissalReason(r.DismissalReason).Valid() {
		return refused(errs.NotOneOf("/dismissalReason", vuln.DismissalReasons()...))
	}
	if r.DismissedUntil != nil {
		switch {
		case r.Status != "" && r.Status != vuln.StatusDismissed:
			return untilNotAllowed()
		case !r.DismissedUntil.After(now):
			return invalid(errs.InvalidValue("/dismissedUntil", errs.ReasonFuture, "The end of a dismissal lies in the future."))
		case r.DismissedUntil.After(now.Add(MaxDismissal + clockSkew)):
			return invalid(errs.InvalidValue("/dismissedUntil", errs.ReasonTooFar, "The end of a dismissal lies at most 365 days ahead."))
		}
	}
	return nil
}

func untilNotAllowed() error {
	return invalid(errs.InvalidValue("/dismissedUntil", errs.ReasonNotForKind, "An end goes with the status dismissed only."))
}

// ValidateBulk is [Request.Validate] for a change of many findings, which has no stored reason to fall back on: a dismissal
// names its reason in the request, and any other status takes none. A dismissal's end is the request's too: one that is not
// sent is none.
func (r Request) ValidateBulk(now time.Time) error {
	if err := r.Validate(true, now); err != nil {
		return err
	}
	switch {
	case r.Status == vuln.StatusDismissed && r.DismissalReason == "":
		return refused(errs.Required("/dismissalReason", "A dismissal needs a dismissal reason."))
	case r.Status != vuln.StatusDismissed && r.DismissalReason != "":
		return invalid(errs.InvalidValue("/dismissalReason", errs.ReasonNotForKind, "A dismissal reason goes with the status dismissed only."))
	}
	return nil
}

// refused is the answer of one refused member that a constructor of errs made.
func refused(f errs.FieldError) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "1 field is invalid.", errs.WithFields(f))
}

func invalid(f errs.FieldError) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "1 field is invalid.", errs.WithFields(f))
}

// Apply changes the findings of ids that the scope lets the caller read, in the transaction tx, and returns one result per
// id in the order of ids (an id that repeats is answered once, at its first position). expected is the revision the caller
// read for a single change, errs.AnyRevision for none; a stale one is the Err of the result. bulk is the identifier every
// event of a bulk change carries, "" for a single change.
func (s *Service) Apply(ctx context.Context, tx meta.Tx, a Actor, sc store.Scope, ids []string, req Request, expected int64, bulk string) ([]Result, error) {
	ids = dedupe(ids)
	locked, err := s.o.Store.Lock(ctx, tx, sc, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]store.Locked, len(locked))
	for _, l := range locked {
		byID[l.ID] = l
	}
	repos, err := s.o.Repositories.List(ctx)
	if err != nil {
		return nil, err
	}
	// The findings name their repository by its qualified name <project>/<key>.
	policy := map[string]vuln.Policy{}
	for _, r := range repos {
		policy[r.Name.String()] = r.VulnerabilityPolicy(s.o.Enabled, s.o.Enforcement)
	}
	out := make([]Result, 0, len(ids))
	for _, id := range ids {
		l, ok := byID[id]
		if !ok {
			out = append(out, Result{
				ID: id, Outcome: Failed, Status: http.StatusNotFound, Code: errs.CodeNotFound,
				Err: errs.E(errs.NotFound, errs.CodeNotFound, "The finding does not exist."),
			})
			continue
		}
		res, err := s.one(ctx, tx, a, l, policy[l.Repository], req, expected, bulk)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, nil
}

func dedupe(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// outcome is what a request leaves a finding with: the status, the dismissal's reason and its end (R-VULN-031).
type outcome struct {
	to     vuln.Status
	reason string
	until  *time.Time
}

// target resolves the status, the dismissal reason and the dismissal's end a request leaves the finding with, or the 422 that
// says they do not fit. A dismissed finding keeps the reason and the end the request does not send.
func target(l store.Locked, req Request) (outcome, error) {
	o := outcome{to: req.Status}
	if o.to == "" {
		o.to = l.Status
	}
	if o.to != vuln.StatusDismissed {
		switch {
		case req.HasReason && req.DismissalReason != "":
			return o, invalid(errs.InvalidValue("/dismissalReason", errs.ReasonNotForKind, "A dismissal reason goes with the status dismissed only."))
		case req.DismissedUntil != nil:
			return o, untilNotAllowed()
		}
		return o, nil
	}
	if l.Status == vuln.StatusDismissed {
		o.reason, o.until = l.DismissalReason, l.DismissedUntil
	}
	if req.HasReason {
		o.reason = req.DismissalReason
	}
	if req.HasUntil {
		o.until = req.DismissedUntil
	}
	if o.reason == "" {
		return o, refused(errs.Required("/dismissalReason", "A dismissal needs a dismissal reason."))
	}
	return o, nil
}

// sameTime reports whether two ends of a dismissal are the same: both none, or the same instant.
func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// rfc3339 is the end of a dismissal as the events carry it, "" for none.
func rfc3339(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func (s *Service) one(ctx context.Context, tx meta.Tx, a Actor, l store.Locked, p vuln.Policy, req Request, expected int64, bulk string) (Result, error) {
	fail := func(err error) (Result, error) {
		var e *errs.Error
		status, code := http.StatusConflict, errs.CodeConflict
		if errors.As(err, &e) {
			status, code = e.Status(), e.Code
		}
		return Result{ID: l.ID, Outcome: Failed, Status: status, Code: code, Err: err}, nil
	}
	if expected != errs.AnyRevision && l.Revision != expected {
		return fail(errs.Stale("The finding", l.Revision))
	}
	o, err := target(l, req)
	if err != nil {
		return fail(err)
	}
	to, reason := o.to, o.reason
	if err := vuln.CheckTransition(l.Status, to); err != nil {
		return fail(err)
	}
	commentChanged := req.HasComment && req.Comment != l.Comment
	if to == l.Status && reason == l.DismissalReason && sameTime(o.until, l.DismissedUntil) && !commentChanged {
		return Result{ID: l.ID, Outcome: Unchanged, Status: http.StatusOK, Revision: l.Revision}, nil
	}
	details := ""
	if bulk != "" || o.until != nil {
		d := map[string]string{}
		if bulk != "" {
			d["bulk"] = bulk
		}
		if o.until != nil {
			d["until"] = rfc3339(o.until)
		}
		b, _ := json.Marshal(d)
		details = string(b)
	}
	rev, err := s.o.Store.SetStatus(ctx, tx, store.Change{
		ID: l.ID, From: string(l.Status), To: string(to), DismissalReason: reason, DismissedUntil: o.until, Comment: req.Comment,
		HasComment: req.HasComment, Actor: a.ID, Expected: l.Revision, Details: details,
	})
	if errors.Is(err, store.ErrStale) {
		return fail(errs.Stale("The finding", l.Revision))
	}
	if err != nil {
		return Result{}, err
	}
	if s.o.FindingsChanged != nil {
		s.o.FindingsChanged(tx, l.RepoID)
	}
	block := blockChange(p, l, to)
	if err := s.record(ctx, tx, a, l, o, bulk, block); err != nil {
		return Result{}, err
	}
	return Result{ID: l.ID, Outcome: Changed, Status: http.StatusOK, Revision: rev}, nil
}

// BlockSet and BlockLifted are the values of `block` in the audit event.
const (
	BlockSet    = vuln.BlockSet
	BlockLifted = "lifted"
)

// blockChange says whether the change sets or lifts a download block under the repository's current policy: the block of the
// finding before and after, by the verdict the download applies (vuln.Verdict, R-VULN-015).
func blockChange(p vuln.Policy, l store.Locked, to vuln.Status) string {
	active := func(st vuln.Status) bool {
		return vuln.Verdict(p, vuln.BlockRow{FindingID: l.ID, AdvisoryID: l.Advisory, Kind: l.Kind, Status: st}, advisory.DataState{Complete: true}).Active()
	}
	before, after := active(l.Status), active(to)
	switch {
	case !before && after:
		return BlockSet
	case before && !after:
		return BlockLifted
	}
	return ""
}

// record writes the audit event of one change, in the transaction of the change (R-OPS-015). A block that is set carries the
// journal entry: a restore to a point before the change would bring the version back (R-OPS-014, R-HA-054); lifting a block
// widens access and is not journaled.
func (s *Service) record(ctx context.Context, tx meta.Tx, a Actor, l store.Locked, o outcome, bulk, block string) error {
	data := map[string]string{
		"finding": l.ID, "package": l.Package, "version": l.Version, "advisory": l.Advisory, "from": string(l.Status), "to": string(o.to),
	}
	if o.reason != "" {
		data["reason"] = o.reason
	}
	if o.until != nil {
		data["until"] = rfc3339(o.until)
	}
	if bulk != "" {
		data["bulk"] = bulk
	}
	if block != "" {
		data["block"] = block
	}
	details, err := json.Marshal(data)
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: audit.EventVulnFindingStatusChanged, Actor: a.Audit, Outcome: audit.Success, Source: a.Source,
		Subject:    audit.Subject{Kind: "finding", ID: l.ID, Name: l.Package + "@" + l.Version},
		Repository: l.Repository, Details: details,
	}
	if block == BlockSet {
		ev.Journal, err = vuln.NewBlockEntry(l.ID, l.RepoID, l.Repository, l.Ecosystem, l.Package, l.Version, l.Advisory, string(l.Kind), l.Severity).JSON()
		if err != nil {
			return err
		}
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// NewBulkID returns the identifier a bulk change's events carry.
func NewBulkID() string { return principal.NewID() }
