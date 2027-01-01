//go:build integration

package postgres

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/scripts"
)

// scriptRows are the scripts of every file and the state of their reading.
const scriptRows = `SELECT coalesce(string_agg(line, E'\n' ORDER BY line), '') FROM (
	SELECT concat_ws('|', r.item_id, r.state, r.sha256 = i.blob_sha256) AS line FROM quader.item_script_reads r JOIN quader.items i ON i.id = r.item_id
	UNION ALL
	SELECT concat_ws('|', item_id, position, name, interpreter, kind, size, lines, bidi, controls, body) FROM quader.item_scripts) l`

// TestR_UI_221_AFilesScriptsAreReplacedWhole: the one writer replaces a file's scripts and the state of their reading, keeps nothing of a
// file that could not be read, writes nothing for bytes the file no longer holds, and the rows go with the file; a file whose bytes were
// replaced says that its scripts are not read, never those of the bytes before. A handful of rows on a clone, about 0.5 s.
func TestR_UI_221_AFilesScriptsAreReplacedWhole(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-item-scripts", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := newM2Fixture(t, admin)
	was, now := f.blob(), f.blob()
	item := f.item(f.repo("scripts", "deb", "local"), "a.deb", was)
	put := func(sha256 []byte, read bool, list ...scripttext.Script) {
		t.Helper()
		if err := db.InTx(t.Context(), func(tx meta.Tx) error {
			qs, err := scripts.Queries(tx)
			if err != nil {
				return err
			}
			return scripts.Put(t.Context(), qs, item, sha256, read, list)
		}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(what, state string, list ...scripttext.Script) {
		t.Helper()
		if err := db.InTx(t.Context(), func(tx meta.Tx) error {
			qs, err := scripts.Queries(tx)
			if err != nil {
				return err
			}
			got, held, err := scripts.Of(t.Context(), qs, item)
			if got != state || !reflect.DeepEqual(held, list) {
				t.Errorf("%s: %s %+v, want %s %+v", what, got, held, state, list)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	post := scripttext.Script{Name: "post", Interpreter: "/bin/sh", Kind: scripttext.Text, Size: 9, Text: "echo é\n", Lines: 1, Bidi: 2, Controls: 1, Rewritten: true}
	long := scripttext.Script{Name: "pre", Kind: scripttext.TooLarge, Size: scripttext.Max + 1}

	want("before the reader", scripttext.Pending)
	put(nil, true, post, long, post)
	want("a first reading", scripttext.Read, post, long, post)
	put(was, true, long)
	want("a second reading", scripttext.Read, long)
	put(now, true, post)
	want("a reading of other bytes", scripttext.Read, long)
	put(was, false, post)
	want("a file that could not be read", scripttext.Unread)
	put(was, true)
	want("a file without a script", scripttext.Read)
	put(was, true, post)
	mustExec(t, admin, `UPDATE quader.items SET blob_sha256 = $1 WHERE id = $2`, now, item)
	want("bytes replaced in place", scripttext.Pending)
	mustExec(t, admin, `DELETE FROM quader.items WHERE id = $1`, item)
	if n := f.count("item_scripts", "true") + f.count("item_script_reads", "true"); n != 0 {
		t.Errorf("%d rows outlive the file", n)
	}
	put(nil, true, post)
}

// TestR_UI_221_AReadingWaitsForAReplacedContent: a reading that begins while a transaction replaces the file's bytes waits for it and then
// speaks of the bytes the file holds: one of the bytes before keeps nothing, one of the bytes now names them. Two transactions at a time
// on a clone, about 0.5 s.
func TestR_UI_221_AReadingWaitsForAReplacedContent(t *testing.T) {
	st := getStack(t)
	cfg, name, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-item-scripts-lock", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := newM2Fixture(t, admin)
	watch := st.admin(t, name)
	was, now := f.blob(), f.blob()
	for _, c := range []struct {
		what string
		read []byte
		want string
	}{
		{"a reading of the bytes before", was, ""},
		{"a reading of the bytes the file holds", nil, "read|t"},
	} {
		item := f.item(f.repo("scripts-"+strings.ReplaceAll(c.what, " ", "-"), "deb", "local"), "a.deb", was)
		tx, err := admin.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), `UPDATE quader.items SET blob_sha256 = $1 WHERE id = $2`, now, item); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			done <- db.InTx(t.Context(), func(tx meta.Tx) error {
				qs, err := scripts.Queries(tx)
				if err != nil {
					return err
				}
				return scripts.Put(t.Context(), qs, item, c.read, true, nil)
			})
		}()
		waits := false
		for deadline := time.Now().Add(20 * time.Second); !waits && len(done) == 0 && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			waits = scalar[bool](t, watch, `SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`)
		}
		if !waits {
			t.Errorf("%s does not wait for the transaction that replaces them", c.what)
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if got := scalar[string](t, admin, `SELECT coalesce((SELECT concat_ws('|', r.state, r.sha256 = i.blob_sha256) FROM quader.item_script_reads r
			JOIN quader.items i ON i.id = r.item_id WHERE r.item_id = $1), '')`, item); got != c.want {
			t.Errorf("%s is kept as %q, want %q", c.what, got, c.want)
		}
	}
}

// TestR_UI_221_AJobHoldsTheItemBeforeItsRows: what a job writes beside a file's scripts is written while the file is held with the bytes the
// job read, so a fill or a delete of it waits at the file; for other bytes neither is written, and no script is where the job wrote no row.
// One file of a few bytes on a clone, about 0.2 s.
func TestR_UI_221_AJobHoldsTheItemBeforeItsRows(t *testing.T) {
	st := getStack(t)
	cfg, name, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-item-scripts-job", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := newM2Fixture(t, admin)
	other := st.admin(t, name)
	was, now := f.blob(), f.blob()
	item := f.item(f.repo("scripts-job", "deb", "local"), "a.deb", was)
	for _, c := range []struct {
		what    string
		read    []byte
		written bool
		called  bool
		rows    int
	}{
		{"other bytes than the file's", now, true, false, 0},
		{"a job that writes no row of its own", was, false, true, 0},
		{"the bytes of the file", was, true, true, 1},
		{"whatever the file holds", nil, true, true, 1},
	} {
		called := false
		if err := db.InTx(t.Context(), func(tx meta.Tx) error {
			qs, err := scripts.Queries(tx)
			if err != nil {
				return err
			}
			return scripts.Beside(t.Context(), qs, item, c.read, func() (bool, error) {
				called = true
				var id int64
				err := other.QueryRow(t.Context(), `SELECT id FROM quader.items WHERE id = $1 FOR UPDATE NOWAIT`, item).Scan(&id)
				if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "55P03" { // lock_not_available
					t.Errorf("%s: the file is not held while the job writes its row: %v", c.what, err)
				}
				return c.written, nil
			}, true, nil)
		}); err != nil {
			t.Fatal(err)
		}
		if n := f.count("item_script_reads", "true"); called != c.called || n != c.rows {
			t.Errorf("%s: the job's own row was asked for: %t, want %t; %d files read, want %d", c.what, called, c.called, n, c.rows)
		}
	}
}

// TestR_DEB_3980_TheMigrationKeepsTheScriptsOfDebian: step 00400 moves what the Debian reader kept, in the order of the page, and says
// nothing of a file whose row an older reader wrote. Three files on a clone, about 0.5 s.
func TestR_DEB_3980_TheMigrationKeepsTheScriptsOfDebian(t *testing.T) {
	_, _, admin := migrated(t, getStack(t))
	f := newM2Fixture(t, admin)
	repo := f.repo("deb-scripts", "deb", "local")
	mustExec(t, admin, "SET search_path TO quader")
	step := func(pattern string) {
		t.Helper()
		steps, err := fs.Glob(postgres.EmbeddedFS(), pattern)
		if err != nil || len(steps) != 1 {
			t.Fatalf("the step %s: %v, %v", pattern, steps, err)
		}
		body, err := fs.ReadFile(postgres.EmbeddedFS(), steps[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := admin.PgConn().Exec(t.Context(), string(body)).ReadAll(); err != nil {
			t.Fatalf("%s: %v", steps[0], err)
		}
	}
	// Back to the tables of 00370.
	mustExec(t, admin, `DROP TABLE item_scripts, item_script_reads`)
	step("*_deb_scripts.sql")
	file := func(name string, reader int, read bool) int64 {
		id := f.item(repo, name+".deb", f.blob())
		mustExec(t, admin, `INSERT INTO deb_binaries (item_id, repo_id, package, version, architecture, source, control) VALUES ($1, $2, $3, '1', 'all', '', 'Package: x')`, id, repo, name)
		mustExec(t, admin, `INSERT INTO deb_contents (item_id, reader, state, scripts_read) VALUES ($1, $2, 'read', $3)`, id, reader, read)
		return id
	}
	two, unread := file("two", 2, true), file("unread", 2, false)
	file("older", 1, false)
	mustExec(t, admin, `INSERT INTO deb_scripts (item_id, name, kind, size, lines, bidi, controls, body) VALUES
		($1, 'postrm', 'text', 7, 1, 3, 4, E'exit 0\n'), ($1, 'config', 'binary', 5, 0, 0, 0, NULL), ($1, 'postinst', 'text', 0, 0, 0, 0, '')`, two)

	step("*_item_scripts.sql")
	want := fmt.Sprintf("%[1]d|1|config||binary|5|0|0|0\n%[1]d|2|postinst||text|0|0|0|0|\n%[1]d|3|postrm||text|7|1|3|4|exit 0\n\n%[1]d|read|t\n%[2]d|unread|t", two, unread)
	if got := scalar[string](t, admin, scriptRows); got != want {
		t.Errorf("the step keeps\n%s\nwant\n%s", got, want)
	}
}
