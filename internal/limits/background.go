package limits

import (
	"context"

	"github.com/guided-traffic/quader/internal/qname"
)

// The charge of a download a person started ahead of a client (remote-curation.md R-CUR-010, R-CUR-015; usage-and-limits.md
// R-LIM-037). The decision is taken when the management API is called, on the replica that answered it: step 9a for the person at
// that moment. The download itself is a job of the worker, often on another replica, so what it is charged to travels with the job as
// a [Ticket], and the worker rebuilds the charge from it with [Engine.Resume] (Q-LIM-54). A probe's background download is the
// system's work ([Charge.AdmitProbe], [Charge.AdmitHeld]), counted in the remote's ceiling of the probe caller's class and in no budget
// key: its row carries a ticket of the system that names that ceiling, or none when the remote has no ceiling for the class (Q-LIM-315).

// Ticket is the charge of a background download as the job carries it: the asker's subject, place, budget key and mode, the
// remote's ceiling the uncached bytes count against, and the budget key's effective figures, which the usage rows record. It
// holds no secret: the subject's reference is a principal ID, a technical token's ID, a CI project or an address prefix
// (R-LIM-001). The zero Ticket is a download that is charged to nobody (a replica without the limits). A probe's ticket
// ([Charge.AdmitProbe]) names the system as its subject and only the ceiling: no budget key, no place, no figures.
type Ticket struct {
	SubjectKind SubjectKind `json:"subjectKind,omitempty"`
	SubjectRef  string      `json:"subjectRef,omitempty"`
	Credential  string      `json:"credential,omitempty"`
	PlaceKind   string      `json:"placeKind,omitempty"`
	ProjectID   string      `json:"projectId,omitempty"`
	ProjectKey  string      `json:"projectKey,omitempty"`
	PlaceRepoID int64       `json:"placeRepoId,omitempty"`
	PlaceRepo   string      `json:"placeRepo,omitempty"`
	Key         string      `json:"key,omitempty"`
	Mode        Mode        `json:"mode,omitempty"`
	Ceiling     string      `json:"ceiling,omitempty"`
	Addressed   string      `json:"addressed,omitempty"`
	Figures     Figures     `json:"figures"`
}

// Charged reports whether the ticket names a budget key.
func (t Ticket) Charged() bool { return t.Key != "" }

// CeilingOnly reports whether the ticket is a probe's: the system's work, counted in a remote's ceiling and in no budget key
// (R-LIM-037, Q-LIM-315).
func (t Ticket) CeilingOnly() bool {
	return t.SubjectKind == KindSystem && t.Key == "" && t.Ceiling != ""
}

// StartBackground decides a background download charged to this charge's subject (R-LIM-037): step 9a (R-LIM-022) for its
// subject, place and budget key at the remote repoID at this moment, which counts its upstream request for the budget key and the
// remote's ceiling. In enforce a refusal starts nothing: the error is the refusal, and no background download is counted (the limit it
// met is recorded). In audit a download that 9a would have refused starts and is recorded as would_limit. ok is false for a charge of
// nothing (a replica without the limits): the download then runs charged to nobody.
func (c *Charge) StartBackground(ctx context.Context, repoID int64) (t Ticket, ok bool, err error) {
	if c == nil || c.e == nil {
		return Ticket{}, false, nil
	}
	bg := c.Background(repoID)
	if _, err := bg.MayFetch(ctx, repoID, false); err != nil {
		bg.pendBg.Store(0)
		bg.Done()
		return Ticket{}, true, err
	}
	t = bg.ticket()
	bg.Done()
	return t, true, nil
}

// AdmitProbe decides the background download a probe starts (R-LIM-037 as revised on 2026-12-04): the download is the
// system's work, not the probe's caller's, since the caller pays for what it asked and an OCI index's download ahead fetches platforms
// it did not ask for. Step 9a of the probe's caller still decides whether it starts (the owner's W-25: the download limits bound it):
// its budget key and the remote's ceiling of its class need room for one upstream request at this moment, checked and not counted
// ([Engine.checkFetch]). In enforce a refusal starts nothing: the error is the refusal, recorded for the caller. In audit a download
// that 9a would have refused starts and is recorded as would_limit. An admitted download counts one background download of the
// system at repoID. Its upstream exchanges and uncached bytes are the system's in the usage store and count in the remote's ceiling
// of the caller's class (the owner's answer of 2026-12-04 to Q-LIM-315), never in the caller's budget key: the ticket names that
// ceiling for the worker ([Engine.Resume]). A remote without a ceiling for the class gives the zero ticket, and the download is
// counted against nothing. Through a virtual repository repoID is the serving member, whose ceiling step 9a reads (Q-LIM-2). ok is
// false for a request that carries no charge (a replica without the limits).
func (c *Charge) AdmitProbe(ctx context.Context, repoID int64) (t Ticket, ok bool, err error) {
	if c == nil || c.e == nil {
		return Ticket{}, false, nil
	}
	chk := c.Background(repoID)
	chk.pendBg.Store(0) // the caller is charged no background download, only its refusal or would_limit
	err = c.e.checkFetch(ctx, chk, repoID)
	chk.Done()
	if err != nil {
		return Ticket{}, true, err
	}
	return c.systemDownload(repoID), true, nil
}

// AdmitHeld is [Charge.AdmitProbe] for a read that was refused until its image is scanned (R-LIM-037, repositories-and-proxy.md
// Q-REPO-8570): the download is the system's as a probe's is, and its start counts one upstream request of the caller (step 9a,
// [Charge.MayFetch]), in its budget key and in the remote's ceiling, because the refused read itself may have sent none. The caller gives
// start back with [Fetch.NotSent] when no download is queued after all.
func (c *Charge) AdmitHeld(ctx context.Context, repoID int64) (t Ticket, start *Fetch, ok bool, err error) {
	if c == nil || c.e == nil {
		return Ticket{}, nil, false, nil
	}
	cnt := c.Background(repoID)
	cnt.pendBg.Store(0) // the caller is charged the upstream request, not the background download
	start, err = cnt.MayFetch(ctx, repoID, false)
	cnt.Done()
	if err != nil {
		return Ticket{}, nil, true, err
	}
	return c.systemDownload(repoID), start, true, nil
}

// systemDownload counts one background download of the system at repoID and returns its ticket: the remote's ceiling of the class of c's
// subject, or the zero ticket when the remote has none for it.
func (c *Charge) systemDownload(repoID int64) (t Ticket) {
	sys := c.e.System(repoID)
	sys.pendBg.Store(1)
	sys.Done()
	if ceil := c.e.ceilingOf(c, repoID); ceil != "" {
		t = Ticket{SubjectKind: KindSystem, SubjectRef: System().Ref, Ceiling: ceil}
	}
	return t
}

// StartDownload decides a person's download ahead of one version (remote-curation.md R-CUR-010, Q-CUR-17): step 9a of the person's
// subject at the remote repo (repoID) for the person's budget key and the remote's ceiling of the person's class
// ([Charge.StartBackground]), and the ticket the row carries to the worker. The POST of the management API that asks
// is no request of the protocol paths: nothing but the background download and its upstream request is counted. ok is false on an
// engine without the limits (a nil engine): the download runs charged to nobody.
func (e *Engine) StartDownload(ctx context.Context, caller Caller, repo qname.Repo, repoID int64) (t Ticket, ok bool, err error) {
	if e == nil {
		return Ticket{}, false, nil
	}
	s, _ := SubjectOf(caller)
	res, key, mode := e.resolve(s, repo)
	c := &Charge{e: e, Subject: s, Resolution: res, Key: key, Mode: mode, Addressed: repo, id: e.nextID(), started: e.now()}
	return c.StartBackground(ctx, repoID)
}

// ticket is the charge as a [Ticket].
func (c *Charge) ticket() Ticket {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.Resolution.Place
	t := Ticket{
		SubjectKind: c.Subject.Kind, SubjectRef: c.Subject.Ref, Credential: c.Subject.Credential,
		PlaceKind: p.Kind.String(), ProjectID: p.ProjectID, ProjectKey: p.ProjectKey, PlaceRepoID: p.RepoID,
		Key: c.Key, Mode: c.Mode, Ceiling: c.ceiling, Figures: c.Resolution.Figures,
	}
	if !p.Repo.IsZero() {
		t.PlaceRepo = p.Repo.String()
	}
	if !c.Addressed.IsZero() {
		t.Addressed = c.Addressed.String()
	}
	return t
}

// placeOf is the place a ticket names.
func (t Ticket) placeOf() Place {
	p := Place{ProjectID: t.ProjectID, ProjectKey: t.ProjectKey, RepoID: t.PlaceRepoID}
	switch t.PlaceKind {
	case PlaceProject.String():
		p.Kind = PlaceProject
	case PlaceRepository.String():
		p.Kind = PlaceRepository
	}
	if r, err := qname.ParseRepo(t.PlaceRepo); err == nil {
		p.Repo = r
	}
	return p
}

// Resume rebuilds the charge of a background download on the replica that runs it, from the ticket the asking replica decided
// (R-LIM-037, Q-LIM-54): the bytes the download reads from the upstream are uncached bytes of the asker's budget key and of the
// remote's ceiling, counted at the flush after they were read; its upstream exchanges after the first, which step 9a counted when
// the download was decided, are upstream requests of the budget key. It counts no second background download, takes no parallel
// lease, is not paced and is checked against nothing: a figure or a ceiling that fills while it runs does not stop it (as a download
// admitted before its budget was used up, H-1006); the next request that needs the upstream finds the window full. The remote
// repository repoID is the one that serves it. Done ends it.
//
// A probe's ticket ([Ticket.CeilingOnly]) gives a charge of the system: its exchanges and uncached bytes are recorded under the
// system as every background request's, and each of them, the first included, counts in the ceiling the ticket names and in no
// budget key (Q-LIM-315). Any other ticket that names no budget key gives nil: the download is charged to the system alone.
func (e *Engine) Resume(t Ticket, repoID int64) *Charge {
	if e == nil {
		return nil
	}
	if t.CeilingOnly() {
		c := e.System(repoID) // the system's charge is neither paced nor leased, and Done ends it
		c.mu.Lock()
		c.ceiling = t.Ceiling // under the lock: the charge is in the buffer the flush walks already
		c.mu.Unlock()
		return c
	}
	if !t.Charged() {
		return nil
	}
	c := &Charge{
		e:          e,
		Subject:    Subject{Kind: t.SubjectKind, Ref: t.SubjectRef, Credential: t.Credential},
		Resolution: Resolution{Place: t.placeOf(), Figures: t.Figures},
		Key:        t.Key, Mode: t.Mode, bg: true, id: e.nextID(), started: e.now(), ceiling: t.Ceiling,
	}
	if r, err := qname.ParseRepo(t.Addressed); err == nil {
		c.Addressed = r
	}
	c.served.Store(repoID)
	c.prepaid.Store(1)
	e.track(c)
	return c
}

// Exchange counts one upstream exchange of a background download (R-LIM-006, Q-LIM-54): the first was counted by step 9a when
// the download was decided, every further one is an upstream request of the budget key at the next flush. A charge that is not
// a resumed person's download counts every exchange: the system's, and a probe's, whose exchanges count in its ceiling
// (Q-LIM-315). The remote engine calls it once per exchange of a background request.
func (c *Charge) Exchange() {
	if c == nil {
		return
	}
	if c.prepaid.CompareAndSwap(1, 0) {
		return
	}
	c.pendUpstream.Add(1)
}
