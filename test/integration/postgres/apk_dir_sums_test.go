//go:build integration

package postgres

import (
	"bytes"
	"context"
	"io/fs"
	"testing"
	"time"

	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TestR_APK_009_TheStepThatAddsADirectorysSums: the step that adds the sums of an architecture directory counts the packages of a local
// repository stored before it with the lengths of their columns, a v3 package in the v3 index alone, and adds up the live ones with their
// directory; a package a remote fetched counts nothing. The step runs a second time on a clone that lost its columns. Five rows of a few
// bytes, under a second.
func TestR_APK_009_TheStepThatAddsADirectorysSums(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	f := newM2Fixture(t, admin)
	local, remote := f.repo("apk-a", "apk", "local"), f.repo("apk-b", "apk", "remote")
	blob := f.blob()
	mustExec(t, admin, `SET search_path TO quader`)
	const sums = `DROP COLUMN v2_bytes, DROP COLUMN v2_decoded, DROP COLUMN v3_bytes, DROP COLUMN v3_decoded`
	mustExec(t, admin, `DROP INDEX apk_packages_dir`)
	mustExec(t, admin, `ALTER TABLE apk_packages `+sums)
	mustExec(t, admin, `CREATE INDEX apk_packages_dir ON apk_packages (repo_id, dir) WHERE state = 'live'`)
	mustExec(t, admin, `ALTER TABLE apk_index_dirs DROP COLUMN packages, `+sums)
	for _, p := range []struct {
		repo                     int64
		dir, name, format, state string
	}{{local, "x86_64", "one", "v2", "live"}, {local, "x86_64", "two", "v3", "live"}, {local, "x86_64", "gone", "v2", "trashed"}, {local, "aarch64", "one", "v2", "live"}, {remote, "x86_64", "one", "v2", "live"}} {
		path := p.dir + "/" + p.name + "-1.apk"
		item := f.item(p.repo, path, blob)
		mustExec(t, admin, `INSERT INTO apk_packages (item_id, repo_id, path, dir, arch, name, version, package_arch, format, identity, datahash, sha256, size, depends, state)
			VALUES ($1, $2, $3, $4, $4, $5, '1', 'noarch', $6, substr($7::bytea, 1, 20), CASE WHEN $6 = 'v2' THEN $7::bytea END, $7, 9, '{a,bc}', $8)`,
			item, p.repo, path, p.dir, p.name, p.format, blob, p.state)
	}
	mustExec(t, admin, `INSERT INTO apk_index_dirs (repo_id, dir) VALUES ($1, 'x86_64'), ($1, 'aarch64')`, local)
	steps, err := fs.Glob(postgres.EmbeddedFS(), "*_apk_dir_sums.sql")
	if err != nil || len(steps) != 1 {
		t.Fatalf("the step: %v, %v", steps, err)
	}
	body, err := fs.ReadFile(postgres.EmbeddedFS(), steps[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.PgConn().Exec(context.Background(), string(body)).ReadAll(); err != nil {
		t.Fatalf("%s: %v", steps[0], err)
	}
	// one: its name, 1, noarch and "a bc" are 14 bytes.
	if got := scalar[string](t, admin, `SELECT string_agg(concat_ws(' ', dir, packages, v2_bytes, v2_decoded, v3_bytes, v3_decoded), ', ' ORDER BY dir) FROM apk_index_dirs`); got !=
		"aarch64 1 14 14 14 0, x86_64 2 14 14 28 0" {
		t.Errorf("the directories keep %s", got)
	}
	if n := scalar[int64](t, admin, `SELECT sum(v2_bytes + v3_bytes) FROM apk_packages WHERE repo_id = $1`, remote); n != 0 {
		t.Errorf("a remote's package counts %d bytes", n)
	}
}

// TestR_APK_009_ADirectorysStateCountsItsLivePackages: after an upload, a move to the trash and a restore the state of a directory names as
// many packages as it has live rows (Q-REPO-673), and its identities are those of the live ones, by name and version (R-APK-018). Two rows
// of a few bytes written through the data port, under a second.
func TestR_APK_009_ADirectorysStateCountsItsLivePackages(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-apk-dir-state", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	s, err := apkdata.New(apkdata.Options{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	f := newM2Fixture(t, admin)
	repo, blob := f.repo("apk-a", "apk", "local"), f.blob()
	const dir = "v3.25/main/x86_64"
	takes := rows.Entries{Packages: 1, V2Bytes: 5, V2Decoded: 6, V3Bytes: 7, V3Decoded: 8}
	items := map[string]int64{}
	upload := func(name string) func(ctx context.Context, tx meta.Tx) error {
		path := dir + "/" + name + "-1.apk"
		items[name] = f.item(repo, path, blob)
		return func(ctx context.Context, tx meta.Tx) error {
			p := rows.Package{
				ItemID: items[name], RepoID: repo, Path: path, Dir: dir, Arch: "x86_64", Name: name, Version: "1", PackageArch: "x86_64",
				Format: rows.FormatV2, Identity: blob[:20], DataHash: blob, SHA256: [32]byte(blob), Size: 9, Takes: takes,
			}
			if err := s.PutPackage(ctx, tx, p); err != nil {
				return err
			}
			return s.DirGains(ctx, tx, repo, dir, takes, nil)
		}
	}
	for _, act := range []struct {
		name string
		do   func(ctx context.Context, tx meta.Tx) error
		want string
	}{
		{"an upload", upload("one"), "one"},
		{"a second upload", upload("two"), "one two"},
		{"a move to the trash", func(ctx context.Context, tx meta.Tx) error {
			if _, err := s.TrashPackage(ctx, tx, repo, items["one"]); err != nil {
				return err
			}
			return s.DirsLose(ctx, tx, repo, []string{dir})
		}, "two"},
		{"a restore", func(ctx context.Context, tx meta.Tx) error {
			back, _, err := s.RestorePackage(ctx, tx, repo, items["one"])
			if err != nil {
				return err
			}
			return s.DirGains(ctx, tx, repo, dir, back, nil)
		}, "one two"},
	} {
		if err := db.InTx(t.Context(), func(tx meta.Tx) error { return act.do(t.Context(), tx) }); err != nil {
			t.Fatalf("%s: %v", act.name, err)
		}
		ids, err := s.DirIdentities(t.Context(), repo, dir)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, id := range ids {
			if got += " " + id.Name; id.Version != "1" || !bytes.Equal(id.Identity, blob[:20]) {
				t.Errorf("after %s the directory names %+v", act.name, id)
			}
		}
		if got != " "+act.want {
			t.Errorf("after %s the directory's identities are%s, want %s", act.name, got, act.want)
		}
		live := scalar[int64](t, admin, `SELECT count(*) FROM quader.apk_packages WHERE repo_id = $1 AND dir = $2 AND state = 'live'`, repo, dir)
		if dirs, err := s.Dirs(t.Context(), repo); err != nil || len(dirs) != 1 || dirs[0].Packages != live || live != int64(len(ids)) {
			t.Errorf("after %s the state is %+v, %v, want %d packages", act.name, dirs, err, live)
		}
	}
}
