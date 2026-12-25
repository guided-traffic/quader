//go:build integration

package postgres

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// noEvents records nothing: the writes under test record no event.
type noEvents struct{}

func (noEvents) RecordTx(context.Context, meta.Tx, audit.Event) error { return nil }
func (noEvents) Record(context.Context, audit.Event)                  {}

// debListed are the sizes of the package files and the sums of the indexes as they are kept.
const debListed = `SELECT coalesce(string_agg(line, E'\n' ORDER BY line), '') FROM (
	SELECT concat_ws(' ', 'file', r.key, b.package, b.architecture, b.index_bytes) AS line FROM quader.deb_binaries b JOIN quader.repositories r ON r.id = b.repo_id
	UNION ALL
	SELECT concat_ws(' ', 'index', r.key, s.suite, s.component, s.architecture, s.paragraphs, s.bytes) FROM quader.deb_index_sums s JOIN quader.repositories r ON r.id = s.repo_id) l`

// TestR_DEB_009_TheSumsOfAnIndex: the migration's step counts packages stored before it exactly as an upload counts them, one in the trash
// can included and a remote's cached file not, and two uploads that wait for one suite with room for one package are counted together:
// one is stored, the other answers 409 and leaves nothing. A handful of rows of some hundred bytes on a clone; the sums' own row says
// the index is nearly full.
func TestR_DEB_009_TheSumsOfAnIndex(t *testing.T) {
	st := getStack(t)
	cfg, name, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-deb-sums", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	store, err := debdata.New(debdata.Options{DB: db, Recorder: noEvents{}})
	if err != nil {
		t.Fatal(err)
	}
	f := newM2Fixture(t, admin)
	local, remote := f.repo("deb-a", "deb", "local"), f.repo("deb-b", "deb", "remote")
	control := func(pkg, arch string) string {
		return "Package: " + pkg + "\nVersion: 1.0-1\nArchitecture: " + arch + "\nMaintainer: Zoë <z@example.org>\nDescription: ein Päckchen\n mit zwei Zeilen\n .\n und Ende\n"
	}
	file := func(pkg, arch string, at ...rows.Coordinate) rows.UploadInput {
		path := "pool/p/" + pkg + "_1.0-1_" + arch + ".deb"
		b := rows.Binary{RepoID: local, Path: path, Size: 10, Package: pkg, Version: "1.0-1", Architecture: arch, Control: control(pkg, arch), Coordinates: at}
		blob := f.blob()
		b.ItemID = f.item(local, path, blob)
		copy(b.SHA256[:], blob)
		return rows.UploadInput{Binary: b}
	}
	put := func(in rows.UploadInput) error {
		return db.InTx(t.Context(), func(tx meta.Tx) error {
			_, err := store.RecordUpload(t.Context(), tx, in)
			return err
		})
	}
	stable, contrib, testing := rows.Coordinate{Suite: "stable", Component: "main"}, rows.Coordinate{Suite: "stable", Component: "contrib"}, rows.Coordinate{Suite: "testing", Component: "main"}
	for _, in := range []rows.UploadInput{file("a", "amd64", stable, contrib), file("b", "all", stable), file("trashed", "amd64", stable, testing)} {
		if err := put(in); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, admin, `UPDATE quader.items SET trashed_at = now() WHERE path LIKE '%/trashed_%'`)
	cached := f.item(remote, "pool/c/cached_1.0-1_amd64.deb", f.blob())
	mustExec(t, admin, `INSERT INTO quader.deb_binaries (item_id, repo_id, package, version, architecture, source, control) VALUES ($1, $2, 'cached', '1.0-1', 'amd64', '', $3)`,
		cached, remote, control("cached", "amd64"))

	// The step, on packages stored without sizes, against what the uploads counted.
	counted := scalar[string](t, admin, debListed)
	mustExec(t, admin, `DROP TABLE quader.deb_index_sums`)
	mustExec(t, admin, `ALTER TABLE quader.deb_binaries DROP COLUMN index_bytes`)
	steps, err := fs.Glob(postgres.EmbeddedFS(), "*_deb_index_sums.sql")
	if err != nil || len(steps) != 1 {
		t.Fatalf("the step: %v, %v", steps, err)
	}
	body, err := fs.ReadFile(postgres.EmbeddedFS(), steps[0])
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, admin, "SET search_path TO quader")
	if _, err := admin.PgConn().Exec(t.Context(), string(body)).ReadAll(); err != nil {
		t.Fatalf("%s: %v", steps[0], err)
	}
	if got := scalar[string](t, admin, debListed); got != counted || counted == "" {
		t.Errorf("the step counts\n%s\nthe uploads counted\n%s", got, counted)
	}

	// One place is left in stable/main for amd64 with all, and two uploads wait at the suite's row.
	mustExec(t, admin, `UPDATE quader.deb_index_sums SET paragraphs = $1 WHERE suite = 'stable' AND component = 'main' AND architecture = 'amd64'`, index.MaxMergedParagraphs/2-2)
	one, two := file("one", "amd64", stable), file("two", "amd64", stable)
	holder := st.admin(t, name)
	mustExec(t, holder, "BEGIN")
	mustExec(t, holder, `SELECT 1 FROM quader.deb_suites WHERE suite = 'stable' FOR NO KEY UPDATE`)
	done := make(chan error, 2)
	for _, in := range []rows.UploadInput{one, two} {
		go func() { done <- put(in) }()
	}
	testenv.WaitFor(t, "both uploads at the suite's row", 10*time.Second, func() bool {
		return scalar[int](t, admin, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 2
	})
	mustExec(t, holder, "COMMIT")
	var refused []error
	for range 2 {
		if err := <-done; err != nil {
			refused = append(refused, err)
		}
	}
	if len(refused) != 1 {
		t.Fatalf("two uploads for one place: %v, want one refused", refused)
	}
	if e, ok := errs.As(refused[0]); !ok || e.Code != errs.CodeDebIndexFull || e.Extensions["architecture"] != "amd64" {
		t.Errorf("the second upload: %v", refused[0])
	}
	if n := f.count("deb_binaries", "package IN ('one', 'two')"); n != 1 {
		t.Errorf("%d of the two are stored, want 1", n)
	}
	if n := scalar[int](t, admin, `SELECT paragraphs FROM quader.deb_index_sums WHERE suite = 'stable' AND component = 'main' AND architecture = 'amd64'`); n != index.MaxMergedParagraphs/2-1 {
		t.Errorf("the index counts %d packages of amd64", n)
	}
}
