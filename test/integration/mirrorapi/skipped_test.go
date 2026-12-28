//go:build integration

package mirrorapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_056_TheVersionsAPassLeftOutAreListed: the versions the plans of a pass leave out (Q-REPO-69110), written through the engine's
// store with the packages' results (no pass runs), are listed by GET …/mirror/skipped by package and version, one per page with limit 1,
// and counted by the status. A package's next plan takes their place, a failure before a plan leaves them, the end of a full pass removes
// those of a package it did not name and keeps those of one that still waits, and a change of the mode removes every one. About 2 s
// against the stack, nearly all of it the replica's start; four rows of about 100 bytes.
func TestR_REPO_056_TheVersionsAPassLeftOutAreListed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "mirrorapi-it", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	store := mirror.NewPGStore(db)
	const job, holder = "0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a20", "0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a21"
	e.seedState("npm-state", `pass_started_at = now() - interval '1 hour', pass_kind = 'full', pass_job_id = '`+job+`', pass_holder = '`+holder+`'`)
	f := mirror.Fence{RepoID: e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-state'`), JobID: job, Holder: holder}
	pending := func(names ...string) {
		t.Helper()
		if _, err := store.AddNames(ctx, f, mirror.Names{Names: names}); err != nil {
			t.Fatal(err)
		}
	}
	skip := func(version string, why discover.SkipReason) discover.Skip {
		return discover.Skip{Version: version, Why: why, Reason: "The sentence of " + version + "."}
	}
	done := func(name string, skips ...discover.Skip) {
		t.Helper()
		if err := store.PackageDone(ctx, f, mirror.PackageResult{Name: name, Now: time.Now(), Planned: true, Skipped: skips}); err != nil {
			t.Fatal(err)
		}
	}
	failed := func(name string, planned bool, skips ...discover.Skip) {
		t.Helper()
		if _, err := store.PackageFailed(ctx, f, mirror.PackageResult{
			Name: name, Now: time.Now(), Planned: planned, Skipped: skips,
			Failure: &remotecuration.Failure{Class: remotecuration.ClassUpstreamError, Detail: "The upstream answered 503."},
		}); err != nil {
			t.Fatal(err)
		}
	}
	const rows = `SELECT COALESCE(string_agg(name || ':' || version || ' ' || reason, ', ' ORDER BY name, version), '') FROM mirror_skipped WHERE repo_id = $1`
	kept := func(t *testing.T, want string) {
		t.Helper()
		if got := e.st.Text(rows, f.RepoID); got != want {
			t.Errorf("kept %q, want %q", got, want)
		}
	}

	pending("alpha", "beta", "gone")
	done("alpha", skip("1.0", discover.SkipSchema1), skip("1.1", discover.SkipForeignLayer))
	done("gone", skip("3.0", discover.SkipNotAccepted))
	failed("beta", true, skip("2.0", discover.SkipNotAccepted))
	path := mirrorPath("npm-state")

	t.Run("listed by package and version, one per page, and counted by the status", func(t *testing.T) {
		e := e.at(t)
		cursor := ""
		for i, want := range []struct{ name, version, reason string }{
			{"alpha", "1.0", "docker_schema1"}, {"alpha", "1.1", "foreign_layer"}, {"beta", "2.0", "not_accepted"}, {"gone", "3.0", "not_accepted"},
		} {
			a := e.do("olga", "GET", path+"/skipped?limit=1"+cursor, nil)
			e.wantStatus(a, http.StatusOK, "")
			page := a.JSON(t)
			items := page["items"].([]any)
			if len(items) != 1 {
				t.Fatalf("page %d = %v", i, page)
			}
			v := items[0].(map[string]any)
			if v["name"] != want.name || v["version"] != want.version || v["reason"] != want.reason || v["detail"] != "The sentence of "+want.version+"." {
				t.Errorf("page %d = %v, want %v", i, v, want)
			}
			next, _ := page["nextCursor"].(string)
			if last := i == 3; last != (next == "") {
				t.Fatalf("page %d: next %q", i, next)
			}
			cursor = "&cursor=" + next
		}
		a := e.do("olga", "GET", path, nil)
		e.wantStatus(a, http.StatusOK, "")
		if n := a.JSON(t)["versionsSkipped"]; n != float64(4) {
			t.Errorf("the status counts %v, want 4", n)
		}
		e.wantStatus(e.do("rex", "GET", mirrorPath("npm-mirror")+"/skipped", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("a package's next plan takes their place, a failure before a plan leaves them", func(t *testing.T) {
		pending("alpha")
		done("alpha", skip("1.1", discover.SkipNotAccepted))
		failed("beta", false)
		kept(t, "alpha:1.1 not_accepted, beta:2.0 not_accepted, gone:3.0 not_accepted")
	})
	t.Run("the end of a full pass removes those of a package it did not name", func(t *testing.T) {
		e := e.at(t)
		// alpha is the pass's own; gone is an earlier pass's, as beta is, which still waits.
		e.st.Exec(`UPDATE mirror_skipped SET skipped_at = now() - interval '2 hours' WHERE repo_id = $1 AND name IN ('beta', 'gone')`, f.RepoID)
		if _, err := store.EndPass(ctx, f, mirror.End{
			Outcome: mirror.OutcomePartial, LastPass: []byte(`{}`), Now: time.Now(), NextPassAt: time.Now().Add(time.Hour), KeepPass: true, Advance: true, Completed: true,
		}); err != nil {
			t.Fatal(err)
		}
		kept(t, "alpha:1.1 not_accepted, beta:2.0 not_accepted")
	})
	t.Run("a change of the mode removes every one", func(t *testing.T) {
		if err := store.ClearInactive(ctx, []int64{f.RepoID}); err != nil {
			t.Fatal(err)
		}
		kept(t, "")
	})
}
