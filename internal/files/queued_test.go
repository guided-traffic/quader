package files

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// queueStore is a sourceStore whose every copy, move and restore is above the synchronous bound; queued are the jobs it was asked for.
type queueStore struct {
	sourceStore
	queued []jobs.EnqueueSpec
}

func (*queueStore) MaxSyncItems() int { return 0 }

func (s *queueStore) EnqueueJob(_ context.Context, e jobs.EnqueueSpec) (items.DeleteResult, error) {
	s.queued = append(s.queued, e)
	return items.DeleteResult{JobID: "job"}, nil
}

func (s *queueStore) keys() []string {
	var out []string
	for _, e := range s.queued {
		if !slices.Contains(out, e.DedupKey) {
			out = append(out, e.DedupKey)
		}
	}
	return out
}

// asker is a caller's rights with the subject its jobs carry.
type asker struct {
	*rights
	sub authz.JobSubject
}

func (a *asker) JobSubject() authz.JobSubject { return a.sub }

func askerOf(sub authz.JobSubject, r *rights) Caller {
	if r.access == nil {
		r.access = &access{}
	}
	c := caller2(r)
	c.Access = &asker{rights: r, sub: sub}
	return c
}

var (
	anna = authz.JobSubject{Kind: principal.KindUser, ID: "u-1", Name: "anna", SessionID: "s-1", Endpoint: "main"}
	ben  = authz.JobSubject{Kind: principal.KindUser, ID: "u-2", Name: "ben", SessionID: "s-2", Endpoint: "main"}
)

// TestR_STOR_019_AQueuedCopyIsOneJobPerRequestAndCaller: two large copies share a job only when every option, both places and the caller
// with its credential are the same (SR-177); a ':' in a path moves nothing from one place to the other, and the key holds no path. Unit
// tier, two rows, microseconds.
func TestR_STOR_019_AQueuedCopyIsOneJobPerRequestAndCaller(t *testing.T) {
	base := CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), TargetPath: "new"}
	with := func(f func(*CopyRequest)) CopyRequest {
		r := base
		f(&r)
		return r
	}
	version := func(pkg, version string) CopyRequest {
		return CopyRequest{Source: qr("held"), Target: qr("open"), Version: &items.CopyVersion{
			Package: "ui", Version: "1.0.0", TargetPackage: pkg, TargetVersion: version,
		}}
	}
	session := anna
	session.SessionID = "s-9"
	endpoint := anna
	endpoint.Endpoint = "partners"
	type ask struct {
		req CopyRequest
		sub authz.JobSubject
	}
	for name, tc := range map[string]struct {
		a, b   ask
		target string // the target's format, "generic" when empty
		same   bool
	}{
		"the same request twice":        {a: ask{base, anna}, b: ask{base, anna}, same: true},
		"the target path left out":      {a: ask{with(func(r *CopyRequest) { r.TargetPath = "" }), anna}, b: ask{with(func(r *CopyRequest) { r.TargetPath = "ui" }), anna}, same: true},
		"a dry run":                     {a: ask{with(func(r *CopyRequest) { r.DryRun = true }), anna}, b: ask{base, anna}},
		"overwrite":                     {a: ask{base, anna}, b: ask{with(func(r *CopyRequest) { r.Overwrite = true }), anna}},
		"stopOnError":                   {a: ask{base, anna}, b: ask{with(func(r *CopyRequest) { r.StopOnError = true }), anna}},
		"copyProperties":                {a: ask{base, anna}, b: ask{with(func(r *CopyRequest) { r.CopyProperties = true }), anna}},
		"a move":                        {a: ask{base, anna}, b: ask{with(func(r *CopyRequest) { r.Move = true }), anna}},
		"another person":                {a: ask{base, anna}, b: ask{base, ben}},
		"another session":               {a: ask{base, anna}, b: ask{base, session}},
		"another endpoint":              {a: ask{base, anna}, b: ask{base, endpoint}},
		"a ':' on the other side":       {a: ask{with(func(r *CopyRequest) { r.SourcePath, r.TargetPath = "ui:2:b", "c" }), anna}, b: ask{with(func(r *CopyRequest) { r.SourcePath, r.TargetPath = "ui", "b:2:c" }), anna}},
		"a version":                     {a: ask{version("", ""), anna}, b: ask{version("ui", "1.0.0"), anna}, target: "copier", same: true},
		"a version to two names":        {a: ask{version("ui", "1.0.0"), anna}, b: ask{version("ui-next", "1.0.0"), anna}, target: "copier"},
		"a version to two version nums": {a: ask{version("ui", "1.0.0"), anna}, b: ask{version("ui", "1.0.1"), anna}, target: "copier"},
	} {
		st := &queueStore{}
		svc, src := heldSource(t, items.Item{ID: 1, Size: 1}, nil, func(r *repository.Repository) {
			if tc.target != "" {
				r.Format = tc.target
			}
		}, false, func(o *Options) { o.Items = st })
		st.sourceStore = *src
		for _, a := range []ask{tc.a, tc.b} {
			if out, err := svc.Copy(t.Context(), askerOf(a.sub, &rights{}), a.req); err != nil || out.Job.JobID == "" {
				t.Fatalf("%s: %+v, %v", name, out, err)
			}
		}
		if got := len(st.keys()) == 1; got != tc.same {
			t.Errorf("%s: one job %v, want %v (keys %v)", name, got, tc.same, st.keys())
		}
		for _, e := range st.queued {
			if want := len(e.Kind) + 1 + 64; len(e.DedupKey) != want {
				t.Errorf("%s: the key %q has %d characters, want the kind and a hash, %d", name, e.DedupKey, len(e.DedupKey), want)
			}
		}
	}
}

// trashFake is a trash can of units, each a deletion of its own; ran are the units a restore or a removal was handed.
type trashFake struct {
	queueStore
	units []items.TrashUnit
	sync  int
	ran   []items.TrashUnit
	// live is what the repository holds of each package, and claims what each restored unit carried.
	live   map[string]items.LiveVersions
	claims map[string]items.RestoreClaim
	// bad is the Key of a unit whose transaction fails, and tried the units of each restore, failed ones too.
	bad   string
	tried [][]string
}

var _ TrashStore = (*trashFake)(nil)

func (s *trashFake) MaxSyncItems() int { return s.sync }

func (s *trashFake) PlanTrash(_ context.Context, sel items.TrashSelection) (items.TrashPlan, error) {
	var p items.TrashPlan
	for _, u := range s.units {
		if u.Operation == sel.Operation || slices.ContainsFunc(u.Files, func(f items.TrashFile) bool { return slices.Contains(sel.IDs, f.ID) }) {
			p.Units = append(p.Units, u)
			p.Items += len(u.Files)
		}
	}
	return p, nil
}

func (s *trashFake) Restore(ctx context.Context, spec items.RestoreSpec) (items.RestoreResult, error) {
	keys, failed := make([]string, len(spec.Units)), false
	for i, u := range spec.Units {
		keys[i], failed = u.Key, failed || s.bad != "" && u.Key == s.bad
	}
	s.tried = append(s.tried, keys)
	if failed {
		return items.RestoreResult{}, errors.New("the transaction failed")
	}
	for _, u := range spec.Units {
		if _, err := spec.Owners(ctx, nil, u.Repo, pathsOf(u)); err != nil {
			return items.RestoreResult{}, err
		}
	}
	s.ran = append(s.ran, spec.Units...)
	if s.claims == nil {
		s.claims = map[string]items.RestoreClaim{}
	}
	maps.Copy(s.claims, spec.Claims)
	return items.RestoreResult{Restored: len(spec.Units)}, nil
}

func pathsOf(u items.TrashUnit) []string {
	var out []string
	for _, f := range u.Files {
		out = append(out, f.Path)
	}
	return out
}

func (s *trashFake) PurgeTrash(ctx context.Context, spec items.PurgeSpec) (int, error) {
	for _, u := range spec.Units {
		if err := spec.Check(ctx, nil, u.Repo, pathsOf(u)); err != nil {
			return 0, err
		}
	}
	s.ran = append(s.ran, spec.Units...)
	return len(spec.Units), nil
}

func (*trashFake) TrashOperations(context.Context, items.TrashOperationsQuery) ([]items.TrashOperation, error) {
	return nil, nil
}

func (*trashFake) TrashEntries(context.Context, items.TrashEntriesQuery) ([]items.TrashEntry, error) {
	return nil, nil
}

func (s *trashFake) LivePackages(context.Context, int64, []string) (map[string]items.LiveVersions, error) {
	return s.live, nil
}

// trashed is a service whose trash can holds the files own/01 to own/50 of the repository "open" (ids firstOwn+1 to firstOwn+50) and secret/60 and
// secret/61 of "held" (ids 60 and 61), each a unit of a deletion named "op-<id>".
func trashed(t *testing.T, sync int) (*Service, *trashFake) {
	t.Helper()
	st := &trashFake{sync: sync}
	unit := func(repo string, repoID, id int64, dir string) items.TrashUnit {
		n := fmt.Sprintf("%02d", id%firstOwn)
		return items.TrashUnit{Key: n, Repo: items.RepoRef{ID: repoID, Name: qr(repo), Class: "local"}, Operation: "op-" + n, Files: []items.TrashFile{{ID: id, Path: dir + n}}}
	}
	for _, id := range upTo(50) {
		st.units = append(st.units, unit("open", 2, id, "own/"))
	}
	st.units = append(st.units, unit("held", 1, 60, "secret/"), unit("held", 1, 61, "secret/"))
	svc, _ := heldSource(t, items.Item{ID: 1}, nil, nil, false, func(o *Options) { o.Items = st })
	return svc, st
}

// firstOwn makes the ids of the own entries as long as those of a used installation: about 25 of them fill 200 characters.
const firstOwn = 1000000

// upTo are the ids of the first n own entries.
func upTo(n int64) []int64 {
	var out []int64
	for i := int64(1); i <= n; i++ {
		out = append(out, firstOwn+i)
	}
	return out
}

// TestR_STOR_023_AQueuedRestoreIsOneJobPerRequestAndCaller: two large restores share a job only when they name the same entries, whatever
// their order, with the same overwrite and the same caller (SR-177): two selections of 40 ids that differ in the last id are two jobs.
// Unit tier, 52 rows, microseconds.
func TestR_STOR_023_AQueuedRestoreIsOneJobPerRequestAndCaller(t *testing.T) {
	req := func(overwrite bool, ids ...int64) TrashRestoreRequest {
		return TrashRestoreRequest{Selection: items.TrashSelection{IDs: ids}, Overwrite: overwrite}
	}
	forty := upTo(40)
	turned := slices.Clone(forty)
	slices.Reverse(turned)
	last := append(upTo(39), firstOwn+41)
	for name, tc := range map[string]struct {
		b    TrashRestoreRequest
		sub  authz.JobSubject
		same bool
	}{
		"the same request": {b: req(false, forty...), sub: anna, same: true},
		"another order":    {b: req(false, turned...), sub: anna, same: true},
		"the last id":      {b: req(false, last...), sub: anna},
		"overwrite":        {b: req(true, forty...), sub: anna},
		"another person":   {b: req(false, forty...), sub: ben},
		"a deletion by id": {b: TrashRestoreRequest{Selection: items.TrashSelection{Operation: "op-01"}}, sub: anna},
	} {
		svc, st := trashed(t, 0)
		for _, a := range []struct {
			req TrashRestoreRequest
			sub authz.JobSubject
		}{{req(false, forty...), anna}, {tc.b, tc.sub}} {
			if out, err := svc.RestoreTrash(t.Context(), askerOf(a.sub, &rights{}), a.req); err != nil || out.Job.JobID == "" {
				t.Fatalf("%s: %+v, %v", name, out, err)
			}
		}
		if got := len(st.keys()) == 1; got != tc.same {
			t.Errorf("%s: one job %v, want %v (keys %v)", name, got, tc.same, st.keys())
		}
	}
}

// TestR_AUTHZ_016_ATrashRequestTellsNothingOfAHiddenRepository: an entry or a deletion of a repository the caller cannot see is an
// unknown one, for a restore and for a removal (SR-185): alone it is the 404 of an unknown id, beside others it is left out without a
// word, in the result, in the choice between an answer and a job, and in the job's arguments. A caller who reads the repository, or whom
// the listing shows an entry of the unit (`deploy` or `manage` on a path of it), gets the 403 that names it. Unit tier, 52 rows,
// microseconds.
func TestR_AUTHZ_016_ATrashRequestTellsNothingOfAHiddenRepository(t *testing.T) {
	text := func(err error) string {
		if e, ok := errs.As(err); ok {
			return e.Code + ": " + e.Detail
		}
		return ""
	}
	hidden := func() Caller { return askerOf(anna, &rights{hidden: "held"}) }
	type act func(c Caller, sel items.TrashSelection) (svc *Service, st *trashFake, err error)
	acts := map[string]act{
		"restore": func(c Caller, sel items.TrashSelection) (*Service, *trashFake, error) {
			svc, st := trashed(t, 100)
			_, err := svc.RestoreTrash(t.Context(), c, TrashRestoreRequest{Selection: sel})
			return svc, st, err
		},
		"removal": func(c Caller, sel items.TrashSelection) (*Service, *trashFake, error) {
			svc, st := trashed(t, 100)
			_, err := svc.PurgeTrash(t.Context(), c, sel)
			return svc, st, err
		},
	}
	for name, do := range acts {
		_, _, unknown := do(hidden(), items.TrashSelection{IDs: []int64{999}})
		if errs.KindOf(unknown) != errs.NotFound {
			t.Fatalf("%s of an unknown id: %v", name, unknown)
		}
		for _, sel := range []items.TrashSelection{{IDs: []int64{60}}, {IDs: []int64{60, 61, 999}}, {Operation: "op-60"}} {
			if _, st, err := do(hidden(), sel); text(err) != text(unknown) || len(st.ran) != 0 {
				t.Errorf("%s of %+v in a hidden repository: %v, of an unknown id: %v", name, sel, err, unknown)
			}
		}
		_, st, err := do(hidden(), items.TrashSelection{IDs: []int64{firstOwn + 1, 60}})
		if err != nil || len(st.ran) != 1 || st.ran[0].Files[0].ID != firstOwn+1 {
			t.Errorf("%s of an own and a hidden entry: %v, ran %+v", name, err, st.ran)
		}
		// Who sees the repository, by its read or by what the listing shows, is told which one refused.
		for who, r := range map[string]*rights{
			"a reader":             {denied: []string{"deploy held", "delete held", "manage held"}},
			"a deployer in hidden": {denied: []string{"read held", "delete held", "manage held"}, hides: "held"},
		} {
			_, st, err := do(askerOf(anna, r), items.TrashSelection{IDs: []int64{firstOwn + 1, 60}})
			if errs.KindOf(err) != errs.Forbidden || !slices.Contains([]string{
				"forbidden: The action deploy is not permitted on every entry the request names in " + qr("held").String() + ".",
				"forbidden: The action delete is not permitted on every entry the request names in " + qr("held").String() + ".",
			}, text(err)) || len(st.ran) != 0 {
				t.Errorf("%s asks for a %s: %v, ran %+v", who, name, err, st.ran)
			}
		}
	}

	// One own entry at a bound of one is answered at once, whatever hidden entry stands beside it; two are a job whose arguments hold
	// the own ones alone.
	svc, st := trashed(t, 1)
	if out, err := svc.RestoreTrash(t.Context(), hidden(), TrashRestoreRequest{Selection: items.TrashSelection{IDs: []int64{firstOwn + 1, 60, 61}}}); err != nil || out.Job.JobID != "" || out.Result.Restored != 1 {
		t.Errorf("an own entry beside two hidden ones: %+v, %v", out, err)
	}
	if _, err := svc.RestoreTrash(t.Context(), hidden(), TrashRestoreRequest{Selection: items.TrashSelection{IDs: []int64{firstOwn + 2, 60, firstOwn + 1}}}); err != nil || len(st.queued) != 1 {
		t.Fatalf("two own entries: %v, %d jobs", err, len(st.queued))
	}
	if a, ok := st.queued[0].Args.(TrashJobArgs); !ok || !slices.Equal(a.Request.Selection.IDs, []int64{firstOwn + 2, firstOwn + 1}) {
		t.Errorf("the job's arguments: %+v", st.queued[0].Args)
	}
}

// TestR_AUTHZ_016_ARestoreJobWhoseRepositoryIsHiddenByNowNamesItNot: a job whose caller lost sight of the repository since it asked ends
// without a further attempt and without the repository's name in its error. Unit tier, one row, microseconds.
func TestR_AUTHZ_016_ARestoreJobWhoseRepositoryIsHiddenByNowNamesItNot(t *testing.T) {
	svc, st := trashed(t, 100)
	begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) {
		return &rights{access: &access{}, hidden: "held"}, nil
	}
	a := TrashJobArgs{Request: TrashRestoreRequest{Selection: items.TrashSelection{IDs: []int64{60}}}}
	_, err := svc.runRestoreJob(t.Context(), "job", &progressed{}, a, anna, begin, &standings{})
	if errs.KindOf(err) != errs.NotFound || !jobs.IsPermanent(err) || len(st.ran) != 0 {
		t.Errorf("%v, permanent %v, ran %+v", err, jobs.IsPermanent(err), st.ran)
	}
}

// progressed counts the files a job's attempt says it is done with.
type progressed struct{ done, total int64 }

func (p *progressed) SaveProgress(_ context.Context, done, total int64, _ jobs.Unit) error {
	p.done, p.total = done, total
	return nil
}

// TestR_STOR_023_ARestoredUnitCarriesTheClaimOfItsName: a unit whose name the shadowing check let pass carries the claim of the name with
// its origin, the repository's own or an upstream's; one the check refused is not restored, and one whose name the repository holds already
// was not checked and carries none (R-REPO-023). Unit tier, six entries in memory, microseconds.
func TestR_STOR_023_ARestoredUnitCarriesTheClaimOfItsName(t *testing.T) {
	unit := func(key, pkg string, own bool) items.TrashUnit {
		return items.TrashUnit{
			Key: key, Repo: items.RepoRef{ID: 2, Name: qr("open"), Class: "local"}, Operation: "op", Package: pkg,
			Files: []items.TrashFile{{ID: 1, Path: "a/" + key, OwnVersion: own}},
		}
	}
	st := &trashFake{
		sync: 100,
		units: []items.TrashUnit{
			unit("first", "vue", true), unit("beside-copies", "react", true), unit("fetched", "svelte", false),
			unit("refused", "lodash", true), unit("held", "ember", true), unit("fetched-again", "react", false),
		},
		live: map[string]items.LiveVersions{"react": {Held: true}, "ember": {Held: true, Own: true}},
	}
	svc, _ := heldSource(t, items.Item{ID: 1}, nil, func(r *repository.Repository) { r.Format = "claims" }, false,
		func(o *Options) { o.Items, o.Formats = st, &shadowSeam{asked: map[string]int{}} })
	if _, err := svc.RestoreTrash(t.Context(), askerOf(anna, &rights{}), TrashRestoreRequest{Selection: items.TrashSelection{Operation: "op"}}); err != nil {
		t.Fatal(err)
	}
	if len(st.ran) != 5 {
		t.Fatalf("restored %+v, want every unit but the refused one", st.ran)
	}
	type claim struct {
		name   string
		origin repository.NameOrigin
	}
	got := map[string]claim{}
	for key, c := range st.claims {
		if c.Repo.Name != qr("open") {
			t.Errorf("%s claims in %s", key, c.Repo.Name)
		}
		got[key] = claim{c.Package, c.Origin}
	}
	want := map[string]claim{
		"first": {"vue", repository.OwnName}, "beside-copies": {"react", repository.OwnName}, "fetched": {"svelte", repository.FetchedName},
	}
	if !maps.Equal(got, want) {
		t.Errorf("the claims are %v, want %v", got, want)
	}
}

// TestR_AUTHZ_018_ARestoreAndAPermanentRemovalAskForTheOwnersOnTheirOwnSubject: a request's restore, each batch of the restore job and a
// permanent removal hand the item store the question about the packages of their files, for the repository, the files, the subject and the
// index their permissions were decided on; a refused permanent removal removes nothing. Unit tier, three entries in memory, microseconds.
func TestR_AUTHZ_018_ARestoreAndAPermanentRemovalAskForTheOwnersOnTheirOwnSubject(t *testing.T) {
	refusal := errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, "owned")
	sel := items.TrashSelection{IDs: upTo(3)}
	batchIdx, idx := new(authz.Index), new(authz.Index)
	for name, tc := range map[string]struct {
		act      func(*Service, Caller) error
		removals bool
		sub      string
		idx      *authz.Index
		refuse   error
	}{
		"a request's restore": {act: func(s *Service, c Caller) error {
			_, err := s.RestoreTrash(t.Context(), c, TrashRestoreRequest{Selection: sel})
			return err
		}, sub: "caller", idx: idx},
		"the job's batches": {act: func(s *Service, _ Caller) error {
			begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) {
				return &rights{access: &access{idx: batchIdx}}, nil
			}
			_, err := s.runRestoreJob(t.Context(), "job", &progressed{}, TrashJobArgs{Request: TrashRestoreRequest{Selection: sel}}, anna, begin, &standings{})
			return err
		}, sub: "anna", idx: batchIdx},
		"a permanent removal": {act: func(s *Service, c Caller) error { _, err := s.PurgeTrash(t.Context(), c, sel); return err }, removals: true, sub: "caller", idx: idx},
		"a refused permanent removal": {
			act: func(s *Service, c Caller) error { _, err := s.PurgeTrash(t.Context(), c, sel); return err }, removals: true, sub: "caller", idx: idx, refuse: refusal,
		},
	} {
		svc, st := trashed(t, 100)
		seam := &sourceSeam{}
		seam.refuse = tc.refuse
		svc.formats = seam
		c := askerOf(anna, &rights{access: &access{idx: idx}})
		c.Subject.Name = "caller"
		if err := tc.act(svc, c); errs.KindOf(err) != errs.KindOf(tc.refuse) || (err != nil) != (tc.refuse != nil) {
			t.Fatalf("%s: %v", name, err)
		}
		asked, other := seam.restores, seam.removals
		if tc.removals {
			asked, other = other, asked
		}
		want := 3
		if tc.refuse != nil {
			want = 1
		}
		if len(asked) != want || len(other) != 0 || tc.refuse != nil && len(st.ran) != 0 {
			t.Fatalf("%s: asked %+v and %+v, ran %d", name, asked, other, len(st.ran))
		}
		for i, rm := range asked {
			if path := fmt.Sprintf("own/%02d", i+1); rm.Repo.Name != qr("open") || !slices.Equal(rm.Files, []string{path}) || rm.Index != tc.idx || rm.Subject.Name != tc.sub {
				t.Errorf("%s: asked %+v, want %s of open for %s", name, rm, path, tc.sub)
			}
		}
	}
}

// TestR_STOR_023_ATrashedFileIsCheckedByItsVersionsPackage: an entry that is a single file, as a format whose files are fetched one by one
// has them, is checked and claims by the package of the version the file belongs to, once for two files of one name; a file of no version
// has no name and is not asked about (R-REPO-023). Unit tier, four entries in memory, microseconds.
func TestR_STOR_023_ATrashedFileIsCheckedByItsVersionsPackage(t *testing.T) {
	unit := func(key, pkg string) items.TrashUnit {
		return items.TrashUnit{
			Key: key, Repo: items.RepoRef{ID: 2, Name: qr("open"), Class: "local"}, Operation: "op",
			Files: []items.TrashFile{{ID: 1, Path: "a/" + key, OwnVersion: pkg != "", Package: pkg}},
		}
	}
	st := &trashFake{sync: 100, units: []items.TrashUnit{
		unit("linux.zip", "acme/null"), unit("darwin.zip", "acme/null"), unit("refused.zip", "lodash"), unit("notes.txt", ""),
	}}
	seam := &shadowSeam{asked: map[string]int{}}
	svc, _ := heldSource(t, items.Item{ID: 1}, nil, func(r *repository.Repository) { r.Format = "claims" }, false,
		func(o *Options) { o.Items, o.Formats = st, seam })
	if _, err := svc.RestoreTrash(t.Context(), askerOf(anna, &rights{}), TrashRestoreRequest{Selection: items.TrashSelection{Operation: "op"}}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/linux.zip", "a/refused.zip"}; !slices.Equal(seam.paths, want) {
		t.Errorf("the check was handed %q, want %q: once per name", seam.paths, want)
	}
	var came []string
	for _, u := range st.ran {
		came = append(came, u.Key)
	}
	if want := []string{"linux.zip", "darwin.zip", "notes.txt"}; !slices.Equal(came, want) {
		t.Errorf("restored %q, want %q", came, want)
	}
	for _, key := range []string{"linux.zip", "darwin.zip"} {
		if c, ok := st.claims[key]; !ok || c.Package != "acme/null" || c.Origin != repository.OwnName {
			t.Errorf("%s claims %q (%v), want acme/null as the repository's own", key, c.Package, c.Origin)
		}
	}
	if len(st.claims) != 2 {
		t.Errorf("%d claims, want the two files' alone", len(st.claims))
	}
}

// TestR_STOR_023_ARestoreJobKeepsARefusedNameRefused: an attempt of the job asks the shadowing check once for a name it does not let pass,
// whose entries are in two batches, and skips the later entry with the first answer, a refusal or an answer that nobody could give
// (Q-STOR-8300); the other name comes back. Unit tier, two rows of thirteen files in memory, milliseconds.
func TestR_STOR_023_ARestoreJobKeepsARefusedNameRefused(t *testing.T) {
	for name, code := range map[string]string{"lodash": errs.CodeShadowsRemotePackage, "unheard": errs.CodeShadowCheckUnavailable} {
		t.Run("R-STOR-023 "+code, func(t *testing.T) {
			unit := func(key, pkg string, files int, dir string) items.TrashUnit {
				u := items.TrashUnit{Key: key, Repo: items.RepoRef{ID: 2, Name: qr("open"), Class: "local"}, Operation: "op", Package: pkg}
				for i := range files {
					u.Files = append(u.Files, items.TrashFile{ID: int64(i + 1), Path: fmt.Sprintf("%s/%s-%d", dir, pkg, i+1), OwnVersion: true})
				}
				return u
			}
			seam := &shadowSeam{asked: map[string]int{}}
			st := &trashFake{units: []items.TrashUnit{unit("1", name, 6, "a"), unit("2", name, 6, "c"), unit("3", "vue", 1, "c")}}
			res, p, err := restoreJob(t, st, seam)
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{"a/" + name + "-1", "c/vue-1"}; !slices.Equal(seam.paths, want) {
				t.Errorf("the check was handed %q, want %q: a name it did not let pass is not asked about again", seam.paths, want)
			}
			if len(st.ran) != 1 || st.ran[0].Package != "vue" || res.Restored != 1 || res.Skipped != 12 {
				t.Errorf("restored %+v, %d files skipped, want vue alone and the twelve files of %s", st.ran, res.Skipped, name)
			}
			for _, m := range res.Messages {
				if m.Code != code {
					t.Errorf("%s was skipped with %q, want the first answer's %q", m.Path, m.Code, code)
				}
			}
			if p.done != 13 || p.total != 13 {
				t.Errorf("the attempt ended at %d of %d files, want 13 of 13", p.done, p.total)
			}
		})
	}
}

// restoreJob runs one attempt of the job that restores the deletion "op" of st, for anna, who may do it.
func restoreJob(t *testing.T, st *trashFake, seam *shadowSeam) (items.RestoreResult, progressed, error) {
	t.Helper()
	svc, _ := heldSource(t, items.Item{ID: 1}, nil, func(r *repository.Repository) { r.Format = "claims" }, false,
		func(o *Options) { o.Items, o.Formats = st, seam })
	begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) {
		return &rights{access: &access{}}, nil
	}
	var p progressed
	res, err := svc.runRestoreJob(t.Context(), "job", &p, TrashJobArgs{Request: TrashRestoreRequest{Selection: items.TrashSelection{Operation: "op"}}},
		anna, begin, &standings{})
	return res, p, err
}

// TestR_STOR_023_ARestoreJobRestoresAFailedBatchUnitByUnit: a batch whose transaction fails is restored again unit by unit, so the one that
// cannot come back stays alone in the trash can, the attempt fails with its path and no other's, and its progress counts every file. Unit
// tier, three units of two files in memory, milliseconds.
func TestR_STOR_023_ARestoreJobRestoresAFailedBatchUnitByUnit(t *testing.T) {
	st := &trashFake{bad: "two"}
	for i, key := range []string{"one", "two", "three"} {
		st.units = append(st.units, items.TrashUnit{
			Key: key, Repo: items.RepoRef{ID: 2, Name: qr("open"), Class: "local"}, Operation: "op",
			Files: []items.TrashFile{{ID: int64(2*i + 1), Path: "a/" + key}, {ID: int64(2*i + 2), Path: "a/" + key + ".sig"}},
		})
	}
	_, p, err := restoreJob(t, st, &shadowSeam{asked: map[string]int{}})
	if err == nil || jobs.IsPermanent(err) || !strings.Contains(err.Error(), "a/two in "+qr("open").String()+": ") ||
		strings.Contains(err.Error(), "a/one") || strings.Contains(err.Error(), "a/three") {
		t.Errorf("the attempt ended with %v, want a failure of a/two alone that another attempt may mend", err)
	}
	if want := [][]string{{"one", "two", "three"}, {"one"}, {"two"}, {"three"}}; !reflect.DeepEqual(st.tried, want) {
		t.Errorf("the restores were of %q, want %q", st.tried, want)
	}
	if len(st.ran) != 2 || st.ran[0].Key != "one" || st.ran[1].Key != "three" {
		t.Errorf("restored %+v, want the units one and three", st.ran)
	}
	if p.done != 6 || p.total != 6 {
		t.Errorf("the attempt ended at %d of %d files, want 6 of 6", p.done, p.total)
	}
}
