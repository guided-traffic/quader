//go:build integration

package mirrorapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_086_TheMirrorsFailedPackagesAreListed: two pending names failed through the engine's store (no pass runs) are listed by
// GET …/mirror/failures, the latest first, one per page with limit 1; a reader of the configuration gets them with the upstream's
// words withheld, a holder of repositories:write-config with them, a reader of the repository 403; the migration's columns hold
// the failure and its time, last_error is gone, and a package filled leaves the list. About 2 s against the stack, nearly all of it
// the replica's start (the steps about 50 ms); two rows of about 600 bytes.
func TestR_REPO_086_TheMirrorsFailedPackagesAreListed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "mirrorapi-it", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	store := mirror.NewPGStore(db)
	const job, holder = "0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10", "0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a11"
	e.seedState("npm-state", `pass_started_at = now(), pass_kind = 'full', pass_job_id = '`+job+`', pass_holder = '`+holder+`'`)
	f := mirror.Fence{RepoID: e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-state'`), JobID: job, Holder: holder}
	if _, err := store.AddNames(ctx, f, mirror.Names{Names: []string{"alpha", "beta"}}); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now().UTC().Truncate(time.Second)
	failed := func(name string, at time.Time, fl remotecuration.Failure) {
		t.Helper()
		fl.At, fl.Attempt = at, 1
		if _, err := store.PackageFailed(ctx, f, mirror.PackageResult{Name: name, Now: at, Failure: &fl}); err != nil {
			t.Fatal(err)
		}
	}
	failed("alpha", t0, remotecuration.Failure{
		Class: remotecuration.ClassUpstreamError, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus, Code: "upstream_error",
		File: "alpha/-/alpha-1.0.0.tgz", Address: upstream + "alpha/-/alpha-1.0.0.tgz", Status: 503, Excerpt: "Service Unavailable",
		Detail: "The upstream answered 503.", Job: job,
	})
	failed("beta", t0.Add(time.Second), remotecuration.Failure{
		Class: remotecuration.ClassBound, Side: remotecuration.SideQuader, Step: remotecuration.StepBody, Code: "upstream_item_too_large",
		Retry: &remotecuration.Retry{Decision: remotecuration.RetryNone, Reason: remotecuration.RetryRepeats},
		Bound: &remotecuration.FailureBound{Key: "upstream_document_bytes", Limit: 100, Value: 200, RaisedBy: errs.RaisedByNobody}, Detail: "Quader does not take it.", Job: job,
	})

	path := mirrorPath("npm-state") + "/failures"
	t.Run("R-REPO-086 the migration's columns hold the failure and its time, and last_error is gone", func(t *testing.T) {
		e := e.at(t)
		if got := e.st.Text(`SELECT string_agg(name || ' ' || (failure->>'class') || ' ' || (failed_at IS NOT NULL)::text, ',' ORDER BY name) FROM mirror_pending WHERE repo_id = $1`, f.RepoID); got != "alpha upstream_error true,beta bound true" {
			t.Errorf("rows = %q", got)
		}
		if n := e.st.Number(`SELECT count(*) FROM information_schema.columns WHERE table_name = 'mirror_pending' AND column_name = 'last_error'`); n != 0 {
			t.Errorf("mirror_pending still has last_error")
		}
	})
	t.Run("R-REPO-086 R-API-010 the latest first, one per page; a reader of the configuration gets the upstream's words withheld", func(t *testing.T) {
		e := e.at(t)
		a := e.do("olga", "GET", path+"?limit=1", nil)
		e.wantStatus(a, http.StatusOK, "")
		page := a.JSON(t)
		items := page["items"].([]any)
		next, _ := page["nextCursor"].(string)
		if len(items) != 1 || items[0].(map[string]any)["name"] != "beta" || items[0].(map[string]any)["permanent"] != true || next == "" {
			t.Fatalf("page 1 = %v", page)
		}
		a = e.do("olga", "GET", path+"?limit=1&cursor="+next, nil)
		e.wantStatus(a, http.StatusOK, "")
		page = a.JSON(t)
		items = page["items"].([]any)
		if len(items) != 1 || page["nextCursor"] != nil {
			t.Fatalf("page 2 = %v", page)
		}
		item := items[0].(map[string]any)
		fl := item["failure"].(map[string]any)
		if item["name"] != "alpha" || item["attempts"] != float64(1) || fl["status"] != float64(503) || fl["excerpt"] != nil || fl["upstreamWithheld"] != true {
			t.Errorf("alpha = %v", item)
		}
	})
	t.Run("R-REPO-086 a holder of repositories:write-config reads the excerpt, a reader of the repository is refused", func(t *testing.T) {
		e := e.at(t)
		a := e.do("ravi", "GET", path, nil)
		e.wantStatus(a, http.StatusOK, "")
		items := a.JSON(t)["items"].([]any)
		if len(items) != 2 || items[1].(map[string]any)["failure"].(map[string]any)["excerpt"] != "Service Unavailable" {
			t.Errorf("items = %v", items)
		}
		e.wantStatus(e.do("rex", "GET", mirrorPath("npm-mirror")+"/failures", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("R-REPO-086 a package filled leaves the list with its failure", func(t *testing.T) {
		e := e.at(t)
		if err := store.PackageDone(ctx, f, mirror.PackageResult{Name: "alpha", Now: time.Now()}); err != nil {
			t.Fatal(err)
		}
		a := e.do("rita", "GET", path, nil)
		e.wantStatus(a, http.StatusOK, "")
		if items := a.JSON(t)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["name"] != "beta" {
			t.Errorf("items = %v", items)
		}
	})
}
