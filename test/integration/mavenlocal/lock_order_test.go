//go:build integration

package mavenlocal

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// aPermanentRemovalHoldsThePackageFirst: while a deploy holds the package's row, a removal for good of the version's POM, by the system and
// from the trash can, waits for it with the POM held and the version's row free, so that the deploy writes the version (a JAR's facts) and
// both end. Another removal may still name the held POM as a lead. What the unit tier cannot show: the locks the statements take. The
// test's own transaction is the deploy, and every wait is read from the database. Two PUTs and one removal a case, files of a few hundred
// bytes.
func aPermanentRemovalHoldsThePackageFirst(t *testing.T, e *env) {
	store := e.r.App.Items()
	ref := items.RepoRef{ID: e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo), Name: qname.Repo{Project: project, Key: repo}, Class: "local", Format: "maven"}
	remove := func(path string, trash bool) error {
		return e.db.InTx(context.Background(), func(tx meta.Tx) error {
			return store.RemoveIn(context.Background(), tx, items.RemoveSpec{
				Repo: ref, Paths: []string{path}, Actor: audit.Actor{Kind: "system", Name: "removal"}, Trash: trash,
			})
		})
	}
	conn, err := pgx.Connect(t.Context(), testenv.PgDSN(t, e.st.Database()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	for _, c := range []struct {
		name, version string
		trashed       bool
		act           func(path string) error
	}{
		{"a removal by the system", "71.0", false, func(path string) error { return remove(path, false) }},
		{"a removal from the trash can", "72.0", true, func(string) error { _, err := store.EmptyTrash(context.Background()); return err }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			path := "org/acme/lib/" + c.version + "/lib-" + c.version
			status(t, e.put(e.tokA, path+".pom", pom(c.version)), http.StatusCreated, "")
			status(t, e.put(e.tokA, path+".jar", []byte("PK\x03\x04 "+c.version)), http.StatusCreated, "")
			file := e.st.Number(`SELECT id FROM items WHERE repo_id = $1 AND path = $2`, ref.ID, path+".pom")
			version := e.st.Number(`SELECT id FROM package_versions WHERE lead_item_id = $1`, file)
			if c.trashed {
				if err := remove(path+".pom", true); err != nil {
					t.Fatal(err)
				}
			}
			deploy, err := conn.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = deploy.Rollback(context.Background()) }()
			if _, err := deploy.Exec(t.Context(), `SELECT 1 FROM quader.packages p JOIN quader.package_versions v ON v.package_id = p.id
				WHERE v.id = $1 FOR UPDATE OF p`, version); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.act(path + ".pom") }()
			testenv.WaitFor(t, "the removal at the package", 20*time.Second, func() bool {
				return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid))`,
					int64(conn.PgConn().PID())) > 0
			})
			free := func(sql string, id int64) bool {
				probe, err := deploy.Begin(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = probe.Rollback(context.Background()) }()
				_, err = probe.Exec(t.Context(), sql+" NOWAIT", id)
				return err == nil
			}
			if !free(`SELECT 1 FROM quader.package_versions WHERE id = $1 FOR NO KEY UPDATE`, version) {
				t.Error("the waiting removal holds the version's row, which the deploy writes")
			}
			if free(`SELECT 1 FROM quader.items WHERE id = $1 FOR UPDATE`, file) {
				t.Error("the waiting removal does not hold its file")
			}
			if !free(`SELECT 1 FROM quader.items WHERE id = $1 FOR KEY SHARE`, file) {
				t.Error("no other removal can name the held file as a lead")
			}
			if err := deploy.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Errorf("the removal: %v", err)
			}
			if n := e.st.Number(`SELECT count(*) FROM items WHERE id = $1`, file); n != 0 {
				t.Error("the file is still there")
			}
		})
	}
}
