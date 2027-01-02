package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// What a unit whose render failed shows, when it is tried again and what is kept of its failure (R-BAS-105, Q-BAS-182335).

// Standing is how a unit stands whose last render failed.
type Standing string

const (
	// StandsReduced: its documents are current, without a part the page works without (pieces.lose).
	StandsReduced Standing = "reduced"
	// StandsKept: its documents are the ones of before; while its content is behind for an hour at most (Failure.Until).
	StandsKept Standing = "kept"
	// StandsWithheld: it has no document, a package but its state.
	StandsWithheld Standing = "withheld"
)

// The classes of a failure (Failure.Reason).
const (
	// ReasonDatabaseTimeout: a statement of the read, or of the builder's own, passed its bound.
	ReasonDatabaseTimeout = "database_timeout"
	// ReasonAnswerFailed: the management API answered the read with another failure.
	ReasonAnswerFailed = "answer_failed"
	// ReasonAnswerUnreadable: the builder could not read the answer.
	ReasonAnswerUnreadable = "answer_unreadable"
	// ReasonStoreFailed: the catalogue's own rows could not be read or written.
	ReasonStoreFailed = "store_failed"
	// ReasonWorkerEnded: the worker that rendered the unit ended before it was done (hand).
	ReasonWorkerEnded = "worker_ended"
	// reasonOvertaken and reasonRunEnded are losses a unit keeps no failure of: another run wrote it at the same time, or the run ended.
	reasonOvertaken = "overtaken"
	reasonRunEnded  = "run_ended"
)

// LossReasons are the reasons a unit not rendered whole is counted under (Options.Losses).
func LossReasons() []string {
	return []string{ReasonDatabaseTimeout, ReasonAnswerFailed, ReasonAnswerUnreadable, ReasonStoreFailed, ReasonWorkerEnded, reasonOvertaken, reasonRunEnded}
}

const (
	// behindFor is how long a unit whose render fails keeps its documents while its content is behind: the hour a change no trigger
	// reported stays at most (catalogueSchedule of the wiring).
	behindFor = time.Hour
	// lateStep is the time between two attempts after the first steps (retryAfter).
	lateStep = time.Hour
	// lostInARow ends the reads of a part of a package's versions after so many that failed one after the other: where one version's
	// statement passes its bound the next one's does too, and a package has thousands. It ends the attempts of a run the same way (spent):
	// three that end alike tell a cause the units share from the fault of one.
	lostInARow = 3
)

// The kinds of unit as a Subject names them.
const (
	SubjectPackage       = "package"
	SubjectDocumentation = "documentation"
	SubjectFiles         = "files"
	SubjectPart          = "part"
)

// Subject names a unit for who reads its failure: a package, the documentation of a Terraform version, a repository's files, or a part of
// the web pages that belongs to the registration as a whole (own.go).
type Subject struct {
	Kind   string `json:"kind"`
	Format string `json:"format"`
	// Name is the package's name as it is shown, or the project whose part it is, Key the normalized one its address uses.
	Name    string `json:"name,omitempty"`
	Key     string `json:"key,omitempty"`
	Version string `json:"version,omitempty"`
	// Repository is the repository of the files or of the part, or one of the public ones that hold the package, `<project>/<key>`.
	Repository string `json:"repository,omitempty"`
	// Part is which part of the web pages it is.
	Part string `json:"part,omitempty"`
}

// Failure is what is kept of a unit whose last render failed.
type Failure struct {
	State Standing
	// Since is the first failure since the last whole render, StateAt since when the unit stands as it does.
	Since, StateAt time.Time
	// Until is when a kept unit whose content is behind loses its documents; zero while only its times are behind.
	Until time.Time
	// TriedAt is the last attempt, Attempts their number.
	TriedAt  time.Time
	Attempts int
	// Reason is the class of the failure; Target, Code and Status the read that failed, its problem's code and its status, where a read did.
	Reason, Target, Code string
	Status               int
	// Print is the unit's fingerprint at the last attempt.
	Print   []byte
	Subject Subject
}

// Next is when the unit is tried again without a change of it: after a step that grows with the attempts, and at the end of its hour. A part
// of the web pages waits for ownStep at most, and for no shorter step where the run went on without it.
func (f Failure) Next() time.Time {
	switch {
	case f.Subject.EndsRun():
		return f.TriedAt.Add(min(retryAfter(f.Attempts), ownStep))
	case f.Subject.Kind == SubjectPart:
		return f.TriedAt.Add(ownStep)
	}
	next := f.TriedAt.Add(retryAfter(f.Attempts))
	if f.State == StandsKept && !f.Until.IsZero() && f.Until.Before(next) {
		return f.Until
	}
	return next
}

// retryAfter is the time between an attempt and the next one.
func retryAfter(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return time.Minute
	case attempts == 2:
		return 5 * time.Minute
	case attempts == 3:
		return 15 * time.Minute
	}
	return lateStep
}

// turn answers what a run does with a unit, and whether it starts with the read that failed last (attempt). A unit that stands whole is
// rendered by its fingerprint (renderOf). Of a failing one a change is rendered at once, and without a change it waits for its next
// attempt, which is a whole render. So does a change of one that ended a worker: an attempt on it may cost the other jobs of the worker
// theirs. What is current of a reduced unit is not held back by the part it lacks: its changes are rendered as a
// whole unit's are.
func turn(kept map[string]Unit, unit string, fp []byte, now time.Time) (what render, attempt, waits bool) {
	f := kept[unit].Failure
	what = renderOf(kept, unit, fp)
	switch {
	case f == nil:
		return what, false, false
	case f.State == StandsReduced && what != renderNone:
		if !now.Before(f.Next()) {
			what = renderAll // the attempt that is due; it writes what changed too
		}
		return what, false, false
	case f.State != StandsReduced && f.Reason != ReasonWorkerEnded && !bytes.Equal(f.Print, fp), !now.Before(f.Next()):
		return renderAll, true, false
	}
	return renderNone, false, true
}

// planned is turn for the run: it counts a unit that waits and notes when it is due.
func (r *run) planned(kept map[string]Unit, unit string, fp []byte) (what render, retry *Failure) {
	what, attempt, waits := turn(kept, unit, fp, r.b.o.Now())
	f := kept[unit].Failure
	if waits {
		r.mu.Lock()
		r.rep.Waiting++
		r.due(f.Next())
		r.mu.Unlock()
	}
	if !attempt {
		f = nil
	}
	return what, f
}

// due notes that a unit is to be tried at at: the run's report names the earliest. r.mu is held, as for the functions below.
func (r *run) due(at time.Time) {
	if r.rep.Next.IsZero() || at.Before(r.rep.Next) {
		r.rep.Next = at
	}
}

// lose counts a unit not rendered whole under its reason.
func (r *run) lose(reason string) {
	if r.failed == nil {
		r.failed = map[string]int{}
	}
	r.failed[reason]++
}

// reduces counts a unit this run leaves without a part; tried says that the run asked for the part.
func (r *run) reduces(f *Failure, tried bool) {
	r.rep.Reduced++
	r.due(f.Next())
	if tried {
		r.lose(f.Reason)
	}
}

// errStill ends an attempt whose first read, the one that failed last, fails again: nothing of the unit was written.
type errStill struct{ error }

func (e errStill) Unwrap() error { return e.error }

// errUntried is a read the run leaves to the next one: fail gets it for a unit whose failure stays the one it had (leave).
type errUntried struct{}

func (errUntried) Error() string { return "the read is left to the next run" }

// spent reports whether the run leaves the attempt t is to the next one: lostInARow probes, one after the other, ended alike. A unit that is
// no attempt is always rendered.
func (r *run) spent(t task) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return t.retry != nil && r.alike >= lostInARow
}

// probed notes how a probe ended, "" for an answer, for spent.
func (r *run) probed(reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if reason != r.still {
		r.still, r.alike = reason, 0
	}
	if reason != "" {
		r.alike++
	}
}

// leave leaves the attempt on a unit to the run after the first step: it counts none, and the unit stands as it does. Only the hour of a
// kept one goes on: it begins where the unit's content is behind now, and at its end the unit is withheld.
func (r *run) leave(ctx context.Context, t task, kept map[string]Unit, refs map[string][]string) {
	now, f := r.b.o.Now(), t.retry
	own, moved := []string(nil), false
	if f.State == StandsKept && (f.Until.IsZero() && !samePart(f.Print, t.fp, partContent) || !f.Until.IsZero() && !now.Before(f.Until)) {
		var err error
		if own, f, err = r.fail(ctx, t, kept, errUntried{}); err != nil {
			r.notKept(t, err)
		}
		if moved = err == nil; moved && f.State == StandsWithheld {
			r.warn(t, f, "a unit of a Bastion's public catalogue is withheld at the end of its hour; it is tried again")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rep.Waiting++
	r.due(now.Add(retryAfter(1)))
	if moved {
		refs[t.unit] = own
		if f.State == StandsWithheld {
			r.rep.Withheld++
		}
	}
}

// probe reads again what failed last, so that an attempt on a unit that still fails costs one read. A read the management API refuses
// now for what it asks (a page's cursor it no longer knows) says nothing about the unit: its whole render does.
func (r *run) probe(ctx context.Context, last *Failure) (err error) {
	if last == nil || last.Target == "" {
		return nil
	}
	defer func() {
		if err != nil {
			r.probed(reasonOf(err))
			return
		}
		r.probed("")
	}()
	a, _, err := r.rd.get(ctx, last.Target)
	var e errRender
	if errors.As(err, &e) && e.status >= http.StatusBadRequest && e.status < http.StatusInternalServerError {
		return nil
	}
	if err == nil && last.Reason == ReasonAnswerUnreadable && a.Status == http.StatusOK {
		if _, perr := Prepare(a.Body, a.ContentType, r.rw); perr != nil {
			err = unreadable(last.Target, a, perr)
		}
	}
	if err != nil {
		return errStill{err}
	}
	return nil
}

// failureOf is the failure err makes of a unit that stood as u did, with its standing still to be set.
func (r *run) failureOf(t task, u Unit, err error) Failure {
	now := r.b.o.Now()
	if errors.Is(err, errUntried{}) {
		f := *u.Failure
		f.StateAt = now
		return f
	}
	f := Failure{Since: now, StateAt: now, TriedAt: now, Attempts: 1, Print: t.fp, Subject: t.subject}
	if u.Failure != nil {
		f.Since, f.Attempts = u.Failure.Since, u.Failure.Attempts+1
	}
	f.Reason = reasonOf(err)
	var e errRender
	if errors.As(err, &e) {
		f.Target, f.Code, f.Status = e.target, e.code, e.status
	}
	return f
}

// stands sets how the unit stands now; since when stays while it is the same.
func (f *Failure) stands(s Standing, before *Failure) {
	f.State = s
	if before != nil && before.State == s {
		f.StateAt = before.StateAt
	}
}

// reasonOf is the class of a failure.
func reasonOf(err error) string {
	var e errRender
	isRead := errors.As(err, &e)
	known, ok := errs.As(err)
	switch {
	case errors.Is(err, errOvertaken):
		return reasonOvertaken
	case errors.Is(err, errWorkerEnded):
		return ReasonWorkerEnded
	case isRead && e.unreadable:
		return ReasonAnswerUnreadable
	case isRead && e.code == errs.CodeDatabaseTimeout, ok && known.Code == errs.CodeDatabaseTimeout:
		return ReasonDatabaseTimeout
	case isRead:
		return ReasonAnswerFailed
	}
	return ReasonStoreFailed
}

// fail keeps the failure err of a unit whose render ended with it, and answers the unit's signature objects. The unit keeps its documents
// while only the times of its checks are behind, since nothing it shows was narrowed; while its content is behind, for behindFor after
// the first render that failed so. Then it is withheld, as is a unit that never stood whole.
func (r *run) fail(ctx context.Context, t task, kept map[string]Unit, err error) ([]string, *Failure, error) {
	u, held := kept[t.unit]
	f := r.failureOf(t, u, err) // its StateAt is now until stands sets it
	before := u.Failure
	var still errStill
	if before != nil && before.State == StandsReduced && errors.As(err, &still) {
		f.stands(StandsReduced, before)
		return u.Refs, &f, r.b.o.Store.Fail(ctx, r.reg.ID, t.unit, f)
	}
	print := u.Fingerprint
	if before != nil && before.State == StandsKept {
		print, f.Until = before.Print, before.Until
	}
	if f.Until.IsZero() && !samePart(print, t.fp, partContent) {
		f.Until = f.StateAt.Add(behindFor)
	}
	withheld := !held || before != nil && before.State == StandsWithheld || !f.Until.IsZero() && !f.StateAt.Before(f.Until)
	if !withheld {
		f.stands(StandsKept, before)
		return u.Refs, &f, r.b.o.Store.Fail(ctx, r.reg.ID, t.unit, f)
	}
	f.Until = time.Time{}
	f.stands(StandsWithheld, before)
	refs, err := r.withhold(ctx, t, &f)
	return refs, &f, err
}

// withhold deletes every document of a unit, those of the render that just failed included; a package's state says so to its page.
func (r *run) withhold(ctx context.Context, t task, f *Failure) ([]string, error) {
	w, err := r.open(ctx, t.unit, false, nil)
	if err != nil {
		return nil, err
	}
	if t.subject.Kind == SubjectPackage {
		if err := w.packageState(t.unit, iface.CataloguePackageStateDocument{Withheld: true}); err != nil {
			return nil, err
		}
	}
	w.failure = f
	return w.finish(ctx, []byte{})
}

// packageState takes the document of a package's state, which w holds.
func (w *pieces) packageState(id string, st iface.CataloguePackageStateDocument) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return w.hold(&rendered{path: iface.CataloguePath{Kind: iface.CataloguePackageState, Package: id}.String(), body: b})
}

// lose takes the failure of a read whose document the page works without, the open findings of a package or of a version: the document is
// left out, a kept one is deleted, and the unit stands reduced. lost is false for a read that did not fail; any other failure is the
// unit's and is answered.
func (w *pieces) lose(ctx context.Context, path iface.CataloguePath, err error) (lost bool, _ error) {
	if err == nil {
		w.inARow = 0
		return false, nil
	}
	var e errRender
	if ctx.Err() != nil || !errors.As(err, &e) {
		return false, err
	}
	if w.lost == nil {
		w.lost = err
	}
	w.inARow++
	w.without = append(w.without, path.String())
	return true, nil
}

// spent reports whether the reads of a part failed so often in a row that the render asks for no further one.
func (w *pieces) spent() bool { return w.inARow >= lostInARow }
