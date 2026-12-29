package wellknown_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// storedAs is the stored repository a reconcile of d leaves.
func storedAs(d wellknown.Declaration) wellknown.Stored {
	return wellknown.Stored{Key: d.Key, Format: d.Format, Class: d.Class, Kind: d.Kind, Address: d.Address(), Fixed: d.Fixed()}
}

func stepsOf(steps []wellknown.Step) []string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		out = append(out, string(s.Op)+" "+s.Key)
	}
	return out
}

// TestR_REPO_067_ThePlanOfTheReconcile holds the steps of R-REPO-067 at the unit tier: what the reconcile writes for each difference
// between the catalog and the stored repositories, without a database. The integration area upstream runs the same against
// PostgreSQL.
func TestR_REPO_067_ThePlanOfTheReconcile(t *testing.T) {
	decls := wellknown.Declared(nil)
	all := make([]wellknown.Stored, 0, len(decls))
	for _, d := range decls {
		all = append(all, storedAs(d))
	}
	with := func(key string, change func(*wellknown.Stored)) []wellknown.Stored {
		out := slices.Clone(all)
		for i := range out {
			if out[i].Key == key {
				change(&out[i])
			}
		}
		return out
	}
	plan := func(t *testing.T, decls []wellknown.Declaration, stored []wellknown.Stored) []wellknown.Step {
		t.Helper()
		steps, err := wellknown.Plan(decls, stored)
		if err != nil {
			t.Fatal(err)
		}
		return steps
	}

	t.Run("R-REPO-067 step 1 an empty project gets one create per declaration, in catalog order: a preset internal, the system repositories private", func(t *testing.T) {
		steps := plan(t, decls, nil)
		if len(steps) != len(decls) || steps[0].Op != wellknown.OpCreate || steps[len(steps)-1].Key != "clamav" {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
		for _, s := range steps {
			want := "internal"
			if s.Decl.Kind == wellknown.KindSystem {
				want = "private"
			}
			if s.Op != wellknown.OpCreate || s.Decl.Level != want {
				t.Errorf("%s %s at %q, want %q", s.Op, s.Key, s.Decl.Level, want)
			}
		}
	})
	t.Run("R-REPO-067 a second run against the same catalog writes nothing", func(t *testing.T) {
		if steps := plan(t, decls, all); len(steps) != 0 {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-067 step 2 a changed URL is written; the account stays while its host stays", func(t *testing.T) {
		stored := with("npmjs", func(s *wellknown.Stored) { s.Address.URL = "https://registry.npmjs.org/old/"; s.HasAccount = true })
		steps := plan(t, decls, stored)
		if len(steps) != 1 || steps[0].Op != wellknown.OpWrite || steps[0].Key != "npmjs" || !steps[0].Write.Address || steps[0].Write.RemoveAccount {
			t.Fatalf("steps = %+v", steps)
		}
	})
	t.Run("step 2 an account goes when the product moves its host", func(t *testing.T) {
		stored := with("npmjs", func(s *wellknown.Stored) { s.Address.URL = "https://npm.example.com/"; s.HasAccount = true })
		steps := plan(t, decls, stored)
		if len(steps) != 1 || !steps[0].Write.RemoveAccount {
			t.Fatalf("steps = %+v", steps)
		}
		stored = with("docker-hub", func(s *wellknown.Stored) {
			s.Address.ExtraHosts = []catalog.PresetHost{{Pattern: "auth.docker.io", SendCredentials: false}}
			s.HasAccount = true
		})
		if steps := plan(t, decls, stored); len(steps) != 1 || !steps[0].Write.RemoveAccount {
			t.Fatalf("a host that newly receives the credential keeps the account: %+v", steps)
		}
	})
	t.Run("R-REPO-067 step 3 an administrator's address stays, and the flag goes once the product's address caught up", func(t *testing.T) {
		stored := with("quay", func(s *wellknown.Stored) { s.Address.URL = "https://mirror.example.com/"; s.Overridden = true })
		if steps := plan(t, decls, stored); len(steps) != 0 {
			t.Fatalf("an override is written over: %v", stepsOf(steps))
		}
		stored = with("quay", func(s *wellknown.Stored) { s.Overridden = true })
		if steps := plan(t, decls, stored); len(steps) != 1 || steps[0].Op != wellknown.OpClearOverride {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-3270 step 2 the pace of a preset is part of its address: it is written while the product's address stands, and an administrator's stays", func(t *testing.T) {
		paced := slices.Clone(decls)
		for i := range paced {
			if paced[i].Key == "quay" {
				paced[i].RequestsPerMinute = 20
			}
		}
		if steps := plan(t, paced, all); len(steps) != 1 || steps[0].Key != "quay" || !steps[0].Write.Address || steps[0].Write.RemoveAccount {
			t.Fatalf("a release that brings a pace: %+v, want quay's address written and its account kept", steps)
		}
		own := with("quay", func(s *wellknown.Stored) { s.Address.RequestsPerMinute, s.Overridden = 5, true })
		if steps := plan(t, paced, own); len(steps) != 0 {
			t.Fatalf("an administrator's pace is written over: %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-067 step 2 the archive keys a preset carries are part of its address", func(t *testing.T) {
		stored := with("debian", func(s *wellknown.Stored) { s.Address.Settings = json.RawMessage(`{"upstreamKeys":"old"}`) })
		if steps := plan(t, decls, stored); len(steps) != 1 || !steps[0].Write.Address {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
		stored = with("debian", func(s *wellknown.Stored) {
			var m map[string]any
			_ = json.Unmarshal(s.Address.Settings, &m)
			m["compression"] = []string{"xz"} // a member the preset does not carry is not compared
			s.Address.Settings, _ = json.Marshal(m)
		})
		if steps := plan(t, decls, stored); len(steps) != 0 {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-070 the fixed members of scanner-trivy are written back, also under an administrator's address", func(t *testing.T) {
		stored := with("scanner-trivy", func(s *wellknown.Stored) {
			s.Fixed.Allow = []string{"aquasec/other"}
			s.Address.URL = "https://mirror.example.com/"
			s.Overridden = true
		})
		steps := plan(t, decls, stored)
		if len(steps) != 1 || !steps[0].Write.Fixed || steps[0].Write.Address {
			t.Fatalf("steps = %+v", steps)
		}
	})
	t.Run("R-REPO-067 step 5 a preset the catalog no longer declares is retired once, and step 4 brings it back", func(t *testing.T) {
		without := slices.DeleteFunc(slices.Clone(decls), func(d wellknown.Declaration) bool { return d.Key == "galaxy" })
		steps := plan(t, without, all)
		if len(steps) != 1 || steps[0].Op != wellknown.OpRetire || steps[0].Key != "galaxy" {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
		retired := with("galaxy", func(s *wellknown.Stored) { s.Retired = true })
		if steps := plan(t, without, retired); len(steps) != 0 {
			t.Fatalf("a retired repository is retired again: %v", stepsOf(steps))
		}
		steps = plan(t, decls, retired)
		if len(steps) != 1 || steps[0].Op != wellknown.OpUnretire {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-067 step 5 a system repository the catalog no longer declares is removed, retired before or not, and only once", func(t *testing.T) {
		// The owner's development database: upstream/scanner-clamav, a local generic system repository of a release that is gone,
		// retired and purged by an earlier run.
		old := wellknown.Stored{Key: "scanner-clamav", Format: "generic", Class: catalog.Local, Kind: wellknown.KindSystem, Retired: true}
		withOld := append(slices.Clone(all), old)
		if steps := plan(t, decls, withOld); len(stepsOf(steps)) != 1 || stepsOf(steps)[0] != "remove scanner-clamav" {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
		old.Retired = false
		if steps := plan(t, decls, append(slices.Clone(all), old)); len(steps) != 1 || steps[0].Op != wellknown.OpRemove {
			t.Fatalf("a system repository not retired yet: steps = %v", stepsOf(steps))
		}
		without := slices.DeleteFunc(slices.Clone(decls), func(d wellknown.Declaration) bool { return d.Key == "scanner-trivy" })
		if got := stepsOf(plan(t, without, all)); !slices.Equal(got, []string{"remove scanner-trivy"}) {
			t.Fatalf("an undeclared scanner-trivy: steps = %v", got)
		}
		// The removal runs as the deletion job: the next run leaves the row to it, and a declaration of its key waits for the row to go.
		deleting := with("scanner-trivy", func(s *wellknown.Stored) { s.Deleting = true })
		if steps := plan(t, without, deleting); len(steps) != 0 {
			t.Fatalf("a system repository being removed is removed again: %v", stepsOf(steps))
		}
		if steps := plan(t, decls, deleting); len(steps) != 0 {
			t.Fatalf("a declaration of a key whose row is being removed: %v", stepsOf(steps))
		}
		// Declared again after the row went: created as on a fresh installation.
		gone := slices.DeleteFunc(slices.Clone(all), func(s wellknown.Stored) bool { return s.Key == "scanner-trivy" })
		if got := stepsOf(plan(t, decls, gone)); !slices.Equal(got, []string{"create scanner-trivy"}) {
			t.Fatalf("steps = %v", got)
		}
		// The rows the plan writes are locked before its first write, in the order of a first publish's pre-commit step (Q-ARCH-1118).
		rec := &recordingStore{stored: withOld}
		if _, err := wellknown.Reconcile(context.Background(), rec, decls); err != nil || !slices.Equal(rec.calls, []string{"lock scanner-clamav", "remove scanner-clamav"}) {
			t.Fatalf("err %v, calls %v", err, rec.calls)
		}
	})
	t.Run("step 5 retirements and removals stand after the declarations, by key", func(t *testing.T) {
		without := slices.DeleteFunc(slices.Clone(decls), func(d wellknown.Declaration) bool { return d.Key == "galaxy" || d.Key == "clamav" })
		stored := append(slices.Clone(all), wellknown.Stored{Key: "a-system", Format: "generic", Class: catalog.Local, Kind: wellknown.KindSystem})
		if got := stepsOf(plan(t, without, stored)); !slices.Equal(got, []string{"remove a-system", "remove clamav", "retire galaxy"}) {
			t.Fatalf("steps = %v", got)
		}
	})
	t.Run("R-REPO-067 step 6 a declared key of another format writes nothing and names the key", func(t *testing.T) {
		stored := with("npmjs", func(s *wellknown.Stored) { s.Format = "oci" })
		_, err := wellknown.Plan(decls, stored)
		if err == nil || !strings.Contains(err.Error(), "upstream/npmjs") {
			t.Fatalf("err = %v", err)
		}
		rec := &recordingStore{stored: stored}
		if _, err := wellknown.Reconcile(context.Background(), rec, decls); err == nil || len(rec.calls) != 0 {
			t.Fatalf("err %v, calls %v", err, rec.calls)
		}
	})
	t.Run("step 6 clamav stored as a remote repository writes nothing and names its class", func(t *testing.T) {
		stored := with("clamav", func(s *wellknown.Stored) { s.Class = catalog.Remote })
		_, err := wellknown.Plan(decls, stored)
		if err == nil || !strings.Contains(err.Error(), "upstream/clamav as a system local repository") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-REPO-075 clamav has no address to write back: the stored one is empty as the declaration's", func(t *testing.T) {
		stored := with("clamav", func(s *wellknown.Stored) { s.Address = wellknown.Address{} })
		if steps := plan(t, decls, stored); len(steps) != 0 {
			t.Fatalf("steps = %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-075 the level of clamav while its clients are on is the administrator's: the reconcile writes nothing back", func(t *testing.T) {
		for _, private := range []bool{true, false} {
			stored := with("clamav", func(s *wellknown.Stored) { s.Fixed.Private = private })
			if steps := plan(t, decls, stored); len(steps) != 0 {
				t.Fatalf("private %v: steps = %v", private, stepsOf(steps))
			}
		}
		stored := with("scanner-trivy", func(s *wellknown.Stored) { s.Fixed.Private = false })
		if steps := plan(t, decls, stored); len(steps) != 1 || !steps[0].Write.Fixed {
			t.Fatalf("scanner-trivy's fixed level is not written back: %v", stepsOf(steps))
		}
	})
	t.Run("R-REPO-067 Reconcile applies the plan through the store and stops at its first error", func(t *testing.T) {
		rec := &recordingStore{fail: "quay"}
		_, err := wellknown.Reconcile(context.Background(), rec, decls)
		if err == nil || !strings.Contains(err.Error(), "quay") {
			t.Fatalf("err = %v", err)
		}
		if got := rec.calls[len(rec.calls)-1]; got != "create quay" {
			t.Fatalf("calls = %v", rec.calls)
		}
	})
}

// TestR_REPO_067_TheReconcilePlansAgainUnderItsLocks holds what Reconcile does with its two plans: the first names the rows to lock, and
// what is written is what the second one, made under the locks, says of those rows. Unit tier, no database; the integration area upstream
// runs one case against PostgreSQL.
func TestR_REPO_067_TheReconcilePlansAgainUnderItsLocks(t *testing.T) {
	decls := wellknown.Declared(nil)
	// The product's address of npmjs moved to another host: the stored one is the release's before.
	all := make([]wellknown.Stored, 0, len(decls))
	for _, d := range decls {
		s := storedAs(d)
		if d.Key == "npmjs" {
			s.Address.URL = "https://npm.example.org/"
		}
		all = append(all, s)
	}
	// run reconciles while change edits the stored repositories when the store locks its rows.
	run := func(t *testing.T, stored []wellknown.Stored, change map[string]func(*wellknown.Stored)) (*recordingStore, wellknown.Result, error) {
		t.Helper()
		rec := &recordingStore{stored: slices.Clone(stored)}
		rec.onLock = func() {
			for i := range rec.stored {
				if c := change[rec.stored[i].Key]; c != nil {
					c(&rec.stored[i])
				}
			}
		}
		res, err := wellknown.Reconcile(context.Background(), rec, decls)
		return rec, res, err
	}
	overridden := func(s *wellknown.Stored) {
		s.Address.URL, s.Overridden, s.HasAccount = "https://mirror.example.com/", true, true
	}

	t.Run("an override the second plan reads leaves nothing to write", func(t *testing.T) {
		rec, res, err := run(t, all, map[string]func(*wellknown.Stored){"npmjs": overridden})
		if err != nil || !slices.Equal(rec.calls, []string{"lock npmjs"}) || len(res.Steps) != 0 || len(res.Deferred) != 0 {
			t.Fatalf("err %v, calls %v, result %+v", err, rec.calls, res)
		}
	})
	t.Run("a mark the second plan no longer reads: the address is written, and the account's removal follows what is stored then", func(t *testing.T) {
		stored := slices.Clone(all)
		for i := range stored {
			if stored[i].Key == "npmjs" {
				stored[i] = storedAs(decls[i])
				stored[i].Overridden = true
			}
		}
		rec, res, err := run(t, stored, map[string]func(*wellknown.Stored){"npmjs": func(s *wellknown.Stored) {
			s.Address.URL, s.Overridden, s.HasAccount = "https://npm.example.org/", false, true
		}})
		if err != nil || !slices.Equal(rec.calls, []string{"lock npmjs", "write npmjs"}) ||
			!slices.Equal(rec.writes, []wellknown.Write{{Address: true, RemoveAccount: true}}) || !slices.Equal(res.Keys(wellknown.OpWrite), []string{"npmjs"}) {
			t.Fatalf("err %v, calls %v, writes %+v, result %+v", err, rec.calls, rec.writes, res)
		}
	})
	t.Run("a step of a row that is not held waits for the next run, and its repository is named once", func(t *testing.T) {
		rec, res, err := run(t, all, map[string]func(*wellknown.Stored){"galaxy": func(s *wellknown.Stored) {
			s.Retired, s.Address.URL = true, "https://galaxy.example.org/" // two steps: declared again, and the address
		}})
		if err != nil || !slices.Equal(rec.calls, []string{"lock npmjs", "write npmjs"}) || !slices.Equal(res.Deferred, []string{"galaxy"}) ||
			!slices.Equal(stepsOf(res.Steps), []string{"write npmjs"}) {
			t.Fatalf("err %v, calls %v, result %+v", err, rec.calls, res)
		}
	})
	t.Run("a repository to create needs no lock: it is created with the steps of the rows held", func(t *testing.T) {
		without := slices.DeleteFunc(slices.Clone(all), func(s wellknown.Stored) bool { return s.Key == "quay" })
		rec, res, err := run(t, without, nil)
		slices.Sort(rec.calls)
		if err != nil || !slices.Equal(rec.calls, []string{"create quay", "lock npmjs", "write npmjs"}) || len(res.Deferred) != 0 {
			t.Fatalf("err %v, calls %v, result %+v", err, rec.calls, res)
		}
	})
	t.Run("a second plan that cannot be applied writes nothing", func(t *testing.T) {
		rec, _, err := run(t, all, map[string]func(*wellknown.Stored){"quay": func(s *wellknown.Stored) { s.Format = "npm" }})
		if err == nil || !strings.Contains(err.Error(), "upstream/quay") || !slices.Equal(rec.calls, []string{"lock npmjs"}) {
			t.Fatalf("err %v, calls %v", err, rec.calls)
		}
	})
	t.Run("the stored repositories are read a second time only where rows are held", func(t *testing.T) {
		for _, c := range []struct {
			name   string
			stored []wellknown.Stored
			reads  int
		}{{"a row to write", all, 2}, {"an empty project", nil, 1}} {
			if rec, _, err := run(t, c.stored, nil); err != nil || rec.reads != c.reads {
				t.Errorf("%s: err %v, %d reads, want %d", c.name, err, rec.reads, c.reads)
			}
		}
	})
}

// recordingStore records the calls of a reconcile; a create of fail fails. onLock runs when rows are locked.
type recordingStore struct {
	stored []wellknown.Stored
	fail   string
	onLock func()
	reads  int
	calls  []string
	writes []wellknown.Write
}

func (r *recordingStore) Stored(context.Context) ([]wellknown.Stored, error) {
	r.reads++
	return slices.Clone(r.stored), nil
}

func (r *recordingStore) Lock(_ context.Context, keys []string) error {
	if len(keys) > 0 {
		r.calls = append(r.calls, "lock "+strings.Join(keys, ","))
		if r.onLock != nil {
			r.onLock()
		}
	}
	return nil
}

func (r *recordingStore) Create(_ context.Context, d wellknown.Declaration) error {
	r.calls = append(r.calls, "create "+d.Key)
	if d.Key == r.fail {
		return errors.New("refused")
	}
	return nil
}

func (r *recordingStore) Write(_ context.Context, d wellknown.Declaration, w wellknown.Write) error {
	r.calls = append(r.calls, "write "+d.Key)
	r.writes = append(r.writes, w)
	return nil
}

func (r *recordingStore) SetOverridden(_ context.Context, key string, _ bool) error {
	r.calls = append(r.calls, "override "+key)
	return nil
}

func (r *recordingStore) Retire(_ context.Context, key string) error {
	r.calls = append(r.calls, "retire "+key)
	return nil
}

func (r *recordingStore) Remove(_ context.Context, key string) error {
	r.calls = append(r.calls, "remove "+key)
	return nil
}

func (r *recordingStore) Unretire(_ context.Context, key string) error {
	r.calls = append(r.calls, "unretire "+key)
	return nil
}
