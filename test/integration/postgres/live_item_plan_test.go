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
// ADR-614, Q-HA-565, Q-ARCH-1297) to generic plans that each server connection keeps, and to the statements its call asks for:
// auto_explain, loaded into the test's own session and set to answer with a notice, shows the plan of the item's statement with the
// lookup's parameters as $n, the same plan for an npm and a Debian call, and the tables of the call's own kind of facts and of no
// other kind. Planned for every call the lookup took 1.3 to 2.5 ms of the server's CPU a download; run as one plan for every kind, it
// spent most of its time starting and ending the parts of the other kinds. One repository and one item of a migrated database, no
// replica.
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

	// call runs the lookup of one kind and returns the plan of its item statement (the notice that scans items, from the scan's line
	// on) and the notices of every statement the call ran.
	qs := q.New(conn)
	call := func(kind string) (item, all string) {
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
		all = strings.Join(notices, "\n")
		for _, n := range notices {
			if i := strings.Index(n, " on items i"); i >= 0 {
				item = n[strings.LastIndex(n[:i], "\n")+1:]
			}
		}
		if item == "" {
			t.Fatalf("no notice of %s holds the plan of the item's statement: %q", kind, notices)
		}
		return item, all
	}
	npm, npmAll := call("npm_local")
	if !regexp.MustCompile(`repo_id = \$\d+\) AND \(path = \$\d+\)`).MatchString(npm) {
		t.Errorf("the lookup did not run on a generic plan: the item is not looked up by parameters\n%s", npm)
	}
	deb, debAll := call("deb_local")
	if deb != npm {
		t.Errorf("the item statements of two kinds ran on two plans:\nnpm_local:\n%s\ndeb_local:\n%s", npm, deb)
	}
	// Every table that only one part of the lookup reads; the call of a kind runs its own and no other.
	parts := []string{
		"npm_tombstones", "deb_tombstones", "nuget_tombstone", "nuget_version", "oci_tombstones", "oci_manifests",
		"oci_references", "deb_remote_entries", "npm_remote_versions", "remote_cache_entries", "vuln_finding",
	}
	for kind, c := range map[string]struct{ own, all string }{"npm_local": {"npm_tombstones", npmAll}, "deb_local": {"deb_tombstones", debAll}} {
		for _, table := range parts {
			if ran := strings.Contains(c.all, " on "+table+" "); ran != (table == c.own) {
				t.Errorf("the lookup of %s ran a plan over %s: %v, want %v\n%s", kind, table, ran, table == c.own, c.all)
			}
		}
	}
}
