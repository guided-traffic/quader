//go:build integration

package postgres

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_ARCH_027_TheItemLookupRunsOnThePlanItsConnectionKeeps holds the item lookup of every download route (live_item, ADR-604,
// Q-HA-565) to one generic plan per server connection: auto_explain, loaded into the test's own session and set to answer with a
// notice, shows the plan of the function's statement with the lookup's parameters as $n, not as the values of the call, and the same
// plan for an npm and a Debian call. Planned for every call, as it was as a statement of its own, the lookup took 1.3 to 2.5 ms of
// the server's CPU a download. One repository and one item of a migrated database, no replica.
func TestR_ARCH_027_TheItemLookupRunsOnThePlanItsConnectionKeeps(t *testing.T) {
	st := getStack(t)
	_, name, admin := migrated(t, st)
	f := &m2Fixture{t: t, admin: admin}
	repo := f.repo("plan-npm-local", "npm", "local")
	const path = "left-pad/-/left-pad-1.0.0.tgz"
	f.item(repo, path, f.blob())

	var mu sync.Mutex
	var notices []string
	cfg, err := pgx.ParseConfig(testenv.PgDSN(t, name))
	if err != nil {
		t.Fatal(err)
	}
	cfg.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		mu.Lock()
		defer mu.Unlock()
		notices = append(notices, n.Message)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for _, s := range []string{
		"LOAD 'auto_explain'", "SET auto_explain.log_min_duration = 0", "SET auto_explain.log_nested_statements = on",
		"SET auto_explain.log_level = notice", "SET client_min_messages = notice",
	} {
		if _, err := conn.Exec(ctx, s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}

	// plan is the plan of the function's statement for one call: the notice that scans items, without its duration and query text.
	qs := q.New(conn)
	plan := func(kind string) string {
		t.Helper()
		mu.Lock()
		notices = nil
		mu.Unlock()
		rows, err := qs.GetLiveItem(ctx, q.GetLiveItemParams{RepoID: repo, Path: path, FactsKind: kind, FactsPackage: "left-pad", FactsVersion: "1.0.0"})
		if err != nil || len(rows) != 1 || rows[0].FactKind != kind {
			t.Fatalf("the lookup of %s: %d rows, %v", kind, len(rows), err)
		}
		mu.Lock()
		defer mu.Unlock()
		for _, n := range notices {
			if i := strings.Index(n, "Index Scan using"); i >= 0 && strings.Contains(n, " on items i") {
				return n[strings.LastIndex(n[:i], "\n")+1:]
			}
		}
		t.Fatalf("no notice of %s holds the plan of the function's statement: %q", kind, notices)
		return ""
	}
	npm := plan("npm_local")
	if !regexp.MustCompile(`repo_id = \$\d+\) AND \(path = \$\d+\)`).MatchString(npm) {
		t.Errorf("the lookup did not run on a generic plan: the item is not looked up by parameters\n%s", npm)
	}
	if deb := plan("deb_local"); deb != npm {
		t.Errorf("the lookups of two kinds ran on two plans:\nnpm_local:\n%s\ndeb_local:\n%s", npm, deb)
	}
}
