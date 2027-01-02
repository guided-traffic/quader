package catalogue

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// The documents of a registration as a whole, which belong to no unit of their own: one that cannot be read is kept as a failure that
// has no document, so that the registration's card names it beside the packages (R-BAS-105, Q-BAS-182335).

// The parts of the web pages a Subject of the kind SubjectPart names.
const (
	// PartFormats, PartRepositories and PartPackages without a project and a repository are the lists a run begins with: the formats, the
	// public projects with their repositories, and the index of the packages.
	PartFormats      = "formats"
	PartRepositories = "repositories"
	PartPackages     = "packages"
	// PartSetup is the set-up of a repository, for every client of its format.
	PartSetup = "setup"
	// PartSignatures are the signature objects the packages name, PartAnchors what verifies them offline.
	PartSignatures = "signatures"
	PartAnchors    = "anchors"
	// PartScanning is what the state says of today's malware signatures and vulnerability database.
	PartScanning = "scanning"
)

const (
	// ownUnits begins the name of a part's row among the units.
	ownUnits = "own/"
	// ownStep is when a part that could not be read is read again at the latest.
	ownStep = 15 * time.Minute
)

// part is a part of the web pages that belongs to the registration as a whole; project and repo are its scope, where it has one.
type part struct {
	name, project string
	repo          repo
}

// firstParts are the parts a run ends without, in the order it reads them.
func firstParts() []part {
	return []part{{name: PartFormats}, {name: PartRepositories}, {name: PartPackages}}
}

func (p part) unit() string {
	switch {
	case p.repo.key != "":
		return ownUnits + p.name + "/" + p.repo.name()
	case p.project != "":
		return ownUnits + p.name + "/" + p.project
	}
	return ownUnits + p.name
}

func (p part) subject() Subject {
	s := Subject{Kind: SubjectPart, Part: p.name, Name: p.project}
	if p.repo.key != "" {
		s.Repository, s.Format = p.repo.name(), p.repo.format
	}
	return s
}

// EndsRun reports whether a run ends where the subject cannot be read, so that every page stays as it was.
func (s Subject) EndsRun() bool {
	return s.Kind == SubjectPart && s.Name == "" && s.Repository == "" && slices.Contains([]string{PartFormats, PartRepositories, PartPackages}, s.Part)
}

// partFails keeps the failure of a part; held says that the catalogue holds what the part showed before. Of the documents of one part the
// first that fails counts, and one the catalogue does not hold. That it cannot be kept ends nothing: the failure is counted and logged.
func (r *run) partFails(ctx context.Context, p part, err error, held bool) Failure {
	unit := p.unit()
	before := r.stood[unit]
	f, counted := r.own[unit]
	if counted && (held || f.State == StandsWithheld) {
		return f
	}
	if !counted {
		f = r.failureOf(task{subject: p.subject()}, before, err)
	}
	stands := StandsWithheld
	if held {
		stands = StandsKept
	}
	f.stands(stands, before.Failure)
	if r.own == nil {
		r.own = map[string]Failure{}
	}
	r.own[unit] = f
	if err := r.b.o.Store.Fail(ctx, r.reg.ID, unit, f); err != nil {
		r.notKept(task{unit: unit}, err)
	}
	return f
}

// countOwn counts the registration's own documents as one unit that failed, once a run, and asks for the next attempt at at.
func (r *run) countOwn(reason string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.ownUnread {
		r.ownUnread = true
		r.rep.Failed++
		r.lose(reason)
	}
	r.due(at)
}

// ends takes the failure err of the run's first part n: the run ends with it, and the card names the part. built says that a run
// completed before, whose pages stay.
func (r *run) ends(ctx context.Context, n int, err error, built bool) error {
	var e errRender
	if ctx.Err() != nil || !errors.As(err, &e) {
		return err
	}
	if r.stood == nil {
		kept, kerr := r.b.o.Store.Units(ctx, r.reg.ID)
		if kerr != nil {
			return errors.Join(err, kerr)
		}
		r.stood = kept
	}
	f := r.partFails(ctx, firstParts()[n], err, built)
	r.countOwn(f.Reason, f.Next())
	return errors.Join(err, r.partsRead(ctx, firstParts()[:n]...))
}

// partsRead takes the failures off of parts that were read.
func (r *run) partsRead(ctx context.Context, parts ...part) error {
	for _, p := range parts {
		if err := r.partStands(ctx, p.unit()); err != nil {
			return err
		}
	}
	return nil
}

// partStands takes the failure of a part off, where it has one.
func (r *run) partStands(ctx context.Context, unit string) error {
	if _, ok := r.stood[unit]; !ok {
		return nil
	}
	_, err := r.b.o.Store.Write(ctx, r.reg.ID, unit, nil, nil, 0, nil)
	return err
}

// ownStand takes the failures off of every part this run read, and of those that are gone with their repository. One it left to the next
// run (stays) keeps its failure.
func (r *run) ownStand(ctx context.Context) error {
	for unit := range r.stood {
		_, failed := r.own[unit]
		if !strings.HasPrefix(unit, ownUnits) || failed || r.left[unit] {
			continue
		}
		if err := r.partStands(ctx, unit); err != nil {
			return err
		}
	}
	return nil
}

// stays leaves a document of the part p as the catalogue holds it, and notes err where it holds none. errUntried leaves the read to the
// next run.
func (r *run) stays(global *pieces, p part, err error, at string, stay func()) {
	stay()
	if errors.Is(err, errUntried{}) {
		if r.left == nil {
			r.left = map[string]bool{}
		}
		r.left[p.unit()] = true
	}
	if global.old[at] == "" {
		r.missing = errors.Join(r.missing, err)
	}
}

// unread takes the failure of a read of the part p, the document at the path at: stay keeps what the catalogue holds of it, the run goes
// on, so that what is public no longer leaves the index, and the next one reads it again after ownStep. Where it holds none, the run fails
// once everything else is written, so that the public set does not name what has no document (Q-BAS-167280). The registration counts as one
// unit not rendered whole, and its card names the part (partFails). Reads that pass the database's bound one after the other end the reads
// of their kind (pieces.spent). Any other failure is the run's and is answered.
func (r *run) unread(ctx context.Context, global *pieces, p part, err error, at string, stay func()) error {
	var e errRender
	if ctx.Err() != nil || !errors.As(err, &e) {
		return err
	}
	r.stays(global, p, err, at, stay)
	reason := reasonOf(err)
	if global.inARow++; reason != ReasonDatabaseTimeout {
		global.inARow = 0
	}
	r.b.o.Log.Warn("a document of a Bastion's public catalogue that belongs to no package could not be read; the one of before stays",
		"bastion", r.reg.Name, "reason", reason, "target", e.target, "status", e.status, "code", e.code)
	f := r.partFails(ctx, p, err, global.old[at] != "")
	r.countOwn(reason, f.Next())
	return nil
}
