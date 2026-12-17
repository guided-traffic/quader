package app

import (
	"context"
	"slices"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	apkformat "github.com/guided-traffic/quader/internal/formats/apk"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
	vulnstore "github.com/guided-traffic/quader/internal/vuln/store"
)

// debAPI is the services of the Debian operations of the management API (wire_deb_api.go). Without a database or without the Debian
// data port the member stays nil and its operation answers 503.
func (a *App) debAPI() v1.DebServices {
	st, db, ok := a.debStore()
	if !ok {
		return v1.DebServices{}
	}
	return v1.DebServices{Coordinates: debCoordinates{st: st, run: db}}
}

// debStore is the Debian data port and the database, false on a replica without either.
func (a *App) debStore() (debformat.Store, *postgres.DB, bool) {
	db := a.database()
	if db == nil {
		return nil, nil, false
	}
	b := part[formatPortsArea](a.parts).bindings
	if b == nil {
		return nil, nil, false
	}
	st, ok := b.Get(debformat.ID).(debformat.Store)
	return st, db, ok
}

// indexStates are the index state reads of the formats that build their index, by format (R-API-090); empty on a replica without the
// data ports, where the read answers 503.
func (a *App) indexStates() map[string]v1.IndexStateService {
	out := map[string]v1.IndexStateService{}
	if st, db, ok := a.debStore(); ok {
		vs := vulnstore.NewAPI(db)
		lines := func(ctx context.Context) (map[string][]runtimeeol.Line, error) {
			return vs.RuntimeLines(ctx, []string{runtimeeol.ProductDebian, runtimeeol.ProductUbuntu})
		}
		out[string(debformat.ID)] = debIndex{st: st, max: a.cfg.Deb.IndexWaitMax, lines: lines, now: time.Now}
	}
	if st, ok := a.apkStore(); ok {
		out[string(apkformat.ID)] = apkIndex{st: st, max: a.cfg.Apk.IndexWaitMax}
	}
	if st, ok := a.rpmStore(); ok {
		out[string(rpmformat.ID)] = rpmIndex{st: st, max: a.cfg.RPM.IndexWaitMax}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// debIndex reads the index state of a local or virtual Debian repository (R-DEB-014, R-API-090): each suite is a unit, with the
// release its codename names (Q-VULN-340).
type debIndex struct {
	st  debformat.Store
	max time.Duration
	// lines reads the release lines of Debian and Ubuntu the source eol stored, one statement per answer; now is the server's clock.
	lines func(ctx context.Context) (map[string][]runtimeeol.Line, error)
	now   func() time.Time
}

var _ v1.IndexStateService = debIndex{}

func stateOf(s rows.Suite) v1.IndexUnitState {
	return v1.IndexUnitState{
		Unit: s.Suite, ChangeSeq: s.ChangeSeq, PublishedSeq: s.BuiltSeq, Generation: s.Generation, PublishedAt: s.ReleaseDate,
		State: s.State, Reason: s.Reason, SignedBy: s.SignedBy,
		Deb: &v1.DebUnitFacts{MergedDates: s.MergedDates, Components: s.Components},
	}
}

// State lists the suites of the repository, each with the release its codename names, judged on the server's day (Q-VULN-340). The lines
// are read only when a suite's name can be a codename.
func (d debIndex) State(ctx context.Context, repoID int64) ([]v1.IndexUnitState, error) {
	list, err := d.st.Suites(ctx, repoID)
	if err != nil {
		return nil, err
	}
	var lines map[string][]runtimeeol.Line
	if d.lines != nil && slices.ContainsFunc(list, func(s rows.Suite) bool { return runtimeeol.SuiteCodename(s.Suite) != "" }) {
		if lines, err = d.lines(ctx); err != nil {
			return nil, err
		}
	}
	out := make([]v1.IndexUnitState, 0, len(list))
	for _, s := range list {
		st := stateOf(s)
		if v, ok := runtimeeol.SuiteVerdict(s.Suite, lines, d.now()); ok {
			st.Deb.Release = &v
		}
		out = append(out, st)
	}
	return out, nil
}

// Wait waits for the suite's published number without holding a transaction.
func (d debIndex) Wait(ctx context.Context, repoID int64, suite string, seq int64, max time.Duration) (v1.IndexUnitState, bool, error) {
	s, found, err := d.st.WaitPublished(ctx, repoID, suite, seq, max)
	return stateOf(s), found, err
}

// MaxWait is deb.index_wait_max.
func (d debIndex) MaxWait() time.Duration { return d.max }

// debCoordinates replaces the coordinates of a stored package file (R-DEB-009).
type debCoordinates struct {
	st  debformat.Store
	run meta.Runner
}

var _ v1.DebCoordinateService = debCoordinates{}

// Replace validates the list, decides deploy for what is added and delete for what is removed on the file's package, and writes the
// change, its properties and its events in one transaction. The sides are decided before the transaction from the file as it was
// read; if the file changed meanwhile so that the change differs, the request is refused instead of being applied unchecked.
func (d debCoordinates) Replace(ctx context.Context, in v1.DebCoordinateChange) (any, error) {
	pairs := make([][2]string, 0, len(in.Coordinates))
	for _, c := range in.Coordinates {
		pairs = append(pairs, [2]string{c.Distribution, c.Component})
	}
	want, err := debformat.CoordinateList(pairs)
	if err != nil {
		return nil, err
	}
	b, found, err := d.st.Binary(ctx, in.RepoID, in.Path)
	if err != nil {
		return nil, err
	}
	if !found || b.Trashed {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no package file at "+in.Path+".")
	}
	added, removed := diff(b.Coordinates, want)
	if len(added) > 0 {
		if err := in.Decide(b.Package, authz.Deploy); err != nil {
			return nil, err
		}
	}
	if len(removed) > 0 {
		if err := in.Decide(b.Package, authz.Delete); err != nil {
			return nil, err
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		// Nothing to change still needs the right to change it.
		if err := in.Decide(b.Package, authz.Deploy); err != nil {
			return nil, err
		}
	}
	if t, tomb, err := d.st.Tombstone(ctx, in.RepoID, in.Path); err != nil {
		return nil, err
	} else if tomb && t.SHA256 == b.SHA256 {
		return nil, errs.E(errs.Conflict, errs.CodeDebWithheld,
			"This file was deleted before a restore and is withheld; an administrator reinstates it with quader admin deb reinstate.")
	}
	var res *rows.CoordinatesChanged
	err = d.run.InTx(ctx, func(tx meta.Tx) error {
		if err := in.Own(ctx, tx, b.Package); err != nil {
			return err
		}
		res, err = d.st.SetCoordinates(ctx, tx, rows.CoordinatesChange{RepoID: in.RepoID, Path: in.Path, Coordinates: want, Actor: in.Actor})
		if err != nil {
			return err
		}
		if !subset(res.Added, added) || !subset(res.Removed, removed) {
			return errs.E(errs.Conflict, errs.CodeConflict, "The coordinates of the file changed while the request was decided; read them and retry.")
		}
		if len(res.Added) == 0 && len(res.Removed) == 0 {
			return nil
		}
		w, err := packages.NewWriter(tx, "deb.")
		if err != nil {
			return err
		}
		if err := w.SetProperties(ctx, b.ItemID, debformat.FileProperties(b, want)); err != nil {
			return err
		}
		ev := rows.CoordinatesChangedEvent{RepoID: in.RepoID, RepoKey: in.Repo.String(), Path: in.Path, Added: res.Added, Removed: res.Removed, Actor: in.Actor}
		if err := d.st.RecordCoordinatesChanged(ctx, tx, ev); err != nil {
			return err
		}
		if len(res.Removed) == 0 {
			return nil
		}
		return d.st.RecordCoordinatesRemoved(ctx, tx, rows.CoordinatesRemoved{
			RepoID: in.RepoID, RepoKey: in.Repo.String(), Path: in.Path, SHA256: b.SHA256, Removed: res.Removed, Actor: in.Actor,
		})
	})
	if err != nil {
		return nil, err
	}
	return debformat.AnswerOf(in.Path, b.Package, b.Version, b.Architecture, b.SHA256[:], rows.UploadResult{Coordinates: want, Suites: res.Suites}), nil
}

// diff is what a replacement adds to and removes from the present coordinates.
func diff(have, want []rows.Coordinate) (added, removed []rows.Coordinate) {
	for _, c := range want {
		if !slices.Contains(have, c) {
			added = append(added, c)
		}
	}
	for _, c := range have {
		if !slices.Contains(want, c) {
			removed = append(removed, c)
		}
	}
	return added, removed
}

func subset(got, decided []rows.Coordinate) bool {
	for _, c := range got {
		if !slices.Contains(decided, c) {
			return false
		}
	}
	return true
}
