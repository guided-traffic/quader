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
	"github.com/guided-traffic/quader/internal/repository"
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
	return v1.DebServices{Coordinates: debCoordinates{st: st, run: db}, Releases: a.debIndex(st, db)}
}

// debIndex is the reader of a Debian repository's suites and their releases.
func (a *App) debIndex(st debformat.Store, db *postgres.DB) debIndex {
	vs := vulnstore.NewAPI(db)
	lines := func(ctx context.Context) (map[string][]runtimeeol.Line, error) {
		return vs.RuntimeLines(ctx, []string{runtimeeol.ProductDebian, runtimeeol.ProductUbuntu})
	}
	return debIndex{st: st, max: a.cfg.Deb.IndexWaitMax, lines: lines, now: time.Now}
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
		out[string(debformat.ID)] = a.debIndex(st, db)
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

var (
	_ v1.IndexStateService    = debIndex{}
	_ v1.UpstreamIndexService = debIndex{}
	_ v1.DebReleaseService    = debIndex{}
)

// maxUpstreamSuites bounds the suites a remote's index state names.
const maxUpstreamSuites = 1000

func stateOf(s rows.Suite) v1.IndexUnitState {
	return v1.IndexUnitState{
		Unit: s.Suite, ChangeSeq: s.ChangeSeq, PublishedSeq: s.BuiltSeq, Generation: s.Generation, PublishedAt: s.ReleaseDate,
		State: s.State, Reason: s.Reason, SignedBy: s.SignedBy,
		Deb: &v1.DebUnitFacts{MergedDates: s.MergedDates, Components: s.Components},
	}
}

// State lists the suites of the repository, each with the release its codename names, judged on the server's day (Q-VULN-340).
func (d debIndex) State(ctx context.Context, repoID int64) ([]v1.IndexUnitState, error) {
	list, err := d.st.Suites(ctx, repoID)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = s.Suite
	}
	release, err := d.releases(ctx, names)
	if err != nil {
		return nil, err
	}
	out := make([]v1.IndexUnitState, 0, len(list))
	for _, s := range list {
		st := stateOf(s)
		st.Deb.Release = release(s.Suite)
		out = append(out, st)
	}
	return out, nil
}

// Upstream lists the suites a remote repository holds a release of, each with the release its codename names (Q-DEB-30090).
func (d debIndex) Upstream(ctx context.Context, repoID int64) ([]v1.UpstreamUnit, error) {
	list, err := d.st.StoredReleases(ctx, repoID, maxUpstreamSuites)
	if err != nil {
		return nil, err
	}
	out := make([]v1.UpstreamUnit, len(list))
	names := make([]string, len(list))
	for i, r := range list {
		names[i] = debformat.SuiteOfDir(r.Dir)
		out[i] = v1.UpstreamUnit{Unit: names[i], PublishedAt: r.ReleaseDate, StoredAt: r.StoredAt}
	}
	release, err := d.releases(ctx, names)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Release = release(names[i])
	}
	return out, nil
}

// SuiteReleases lists the releases the suites' codenames name, each release once, in the order of the suites.
func (d debIndex) SuiteReleases(ctx context.Context, suites []string) ([]runtimeeol.Verdict, error) {
	release, err := d.releases(ctx, suites)
	if err != nil {
		return nil, err
	}
	var out []runtimeeol.Verdict
	for _, s := range suites {
		v := release(s)
		if v != nil && !slices.ContainsFunc(out, func(o runtimeeol.Verdict) bool { return o.Product == v.Product && o.Release == v.Release }) {
			out = append(out, *v)
		}
	}
	return out, nil
}

// releases answers the release a suite's codename names, nil for a suite that names none. The lines are read once, and only when one of
// the names can be a codename.
func (d debIndex) releases(ctx context.Context, suites []string) (func(suite string) *runtimeeol.Verdict, error) {
	var lines map[string][]runtimeeol.Line
	if d.lines != nil && slices.ContainsFunc(suites, func(s string) bool { return runtimeeol.SuiteCodename(s) != "" }) {
		var err error
		if lines, err = d.lines(ctx); err != nil {
			return nil, err
		}
	}
	today := d.now()
	return func(suite string) *runtimeeol.Verdict {
		if v, ok := runtimeeol.SuiteVerdict(suite, lines, today); ok {
			return &v
		}
		return nil
	}, nil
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
// change, its properties and its event in one transaction. The sides are decided before the transaction from the file as it was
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
	var res *rows.CoordinatesChanged
	// The repository's row first, as the removal of the repository takes it, since a new suite's row names the repository; then the
	// package's row, as every writer of its files' coordinates takes it (Q-DEB-76730), the claim's and the file's rows, in the order of a
	// publish and a removal (Q-ARCH-207040).
	err = d.run.InTx(ctx, func(tx meta.Tx) error {
		if err := repository.HoldForWrite(ctx, tx, in.RepoID, in.Repo); err != nil {
			return err
		}
		w, err := packages.NewWriter(tx, "deb.")
		if err != nil {
			return err
		}
		if _, _, err := w.EnsureLocked(ctx, in.RepoID, b.Package, b.Package); err != nil {
			return err
		}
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
		if err := w.SetProperties(ctx, b.ItemID, rows.FileProperties(b, want)); err != nil {
			return err
		}
		return d.st.RecordCoordinatesChanged(ctx, tx, rows.CoordinatesChangedEvent{
			RepoID: in.RepoID, RepoKey: in.Repo.String(), Path: in.Path, SHA256: b.SHA256, Added: res.Added, Removed: res.Removed,
			Coordinates: want, Actor: in.Actor,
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
