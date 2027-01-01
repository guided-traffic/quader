//go:build integration

package postgres

import (
	"bytes"
	"context"
	"fmt"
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
	f := newM2Fixture(t, admin)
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
	deb, debAll := call("index_unit")
	if deb != npm {
		t.Errorf("the item statements of two kinds ran on two plans:\nnpm_local:\n%s\nindex_unit:\n%s", npm, deb)
	}
	// Every table that only one part of the lookup reads; the call of a kind runs its own and no other.
	parts := []string{
		"npm_tombstones", "index_holds", "nuget_tombstone", "nuget_version", "oci_manifests",
		"oci_references", "deb_remote_entries", "rpm_remote_packages", "npm_remote_versions", "remote_cache_entries", "vuln_finding",
	}
	for kind, c := range map[string]struct{ own, all string }{"npm_local": {"npm_tombstones", npmAll}, "index_unit": {"index_holds", debAll}} {
		for _, table := range parts {
			if ran := strings.Contains(c.all, " on "+table+" "); ran != (table == c.own) {
				t.Errorf("the lookup of %s ran a plan over %s: %v, want %v\n%s", kind, table, ran, table == c.own, c.all)
			}
		}
	}
	t.Run("R-RPM-016 the kind rpm_remote names a package file by its version row, else by the parsed row of its path", func(t *testing.T) {
		f := f.at(t)
		rpmRemoteFacts(t, admin, f, qs)
	})
	t.Run("R-DEB-036 the kind deb_remote names a package file by the index row of its bytes", func(t *testing.T) {
		f := f.at(t)
		debRemoteFacts(t, admin, f, qs)
	})
}

// rpmRemoteFacts: the facts of a remote's RPM package file (servefacts.RPMRemote) are the checksum the parsed row of its first root names, and
// the package and version of its version row, else those of the parsed row; the version row of a file marked rpm.unread, which its file name
// gave it, names nothing, and neither does a parsed row whose checksum is not that of the stored bytes. One item and three rows.
func rpmRemoteFacts(t *testing.T, admin *pgx.Conn, f *m2Fixture, qs *q.Queries) {
	t.Helper()
	repo, path := f.repo("rpm-facts-remote", "rpm", "remote"), "Packages/tool.rpm"
	sum := f.blob() // its SHA-1 and its SHA-512 are zeros
	item := f.item(repo, path, sum)
	hash := func(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }
	var row []byte // the checksum of the first root's row
	want := func(what string, pkg, version string) {
		t.Helper()
		rows, err := qs.GetLiveItem(context.Background(), q.GetLiveItemParams{RepoID: repo, Path: path, FactsKind: "rpm_remote"})
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %d rows, %v", what, len(rows), err)
		}
		r := rows[0]
		listed := row != nil
		if r.FactKind != "rpm_remote" || r.FactRpmRemoteListed != listed || !bytes.Equal(r.FactRpmRemoteChecksum, row) ||
			r.FactRpmRemotePackage != pkg || r.FactRpmRemoteVersion != version {
			t.Errorf("%s: kind %q, listed %v, checksum %x, %q %q; want %v %q %q", what, r.FactKind, r.FactRpmRemoteListed, r.FactRpmRemoteChecksum,
				r.FactRpmRemotePackage, r.FactRpmRemoteVersion, listed, pkg, version)
		}
	}
	want("nothing names it", "", "")
	mustExec(t, admin, `WITH p AS (INSERT INTO quader.packages (repo_id, name, display_name) VALUES ($1, 'tool', 'tool') RETURNING id),
		v AS (INSERT INTO quader.package_versions (package_id, version, display_version, lead_item_id, sort_key, prerelease)
		        SELECT id, '1:1.0-1', '1:1.0-1', $2, '\x00', false FROM p RETURNING id)
		UPDATE quader.items SET version_id = (SELECT id FROM v) WHERE id = $2`, repo, item)
	want("its version row", "tool", "1:1.0-1")
	mustExec(t, admin, `INSERT INTO quader.item_properties (item_id, key, value) VALUES ($1, 'rpm.unread', 'rpm_malformed')`, item)
	want("a version row of its file name", "", "")
	for i, root := range []string{"a", "b"} {
		mustExec(t, admin, `INSERT INTO quader.rpm_remote_roots (repo_id, root, repomd, repomd_sha256, keys_sha256, fetched_at) VALUES ($1, $2, '\x00', $3, $3, now())`,
			repo, root, hash(9))
		mustExec(t, admin, `INSERT INTO quader.rpm_remote_packages (repo_id, root, path, name, evr, arch, size, checksum_type, checksum)
			VALUES ($1, $2, $3, 'listed', $4, 'noarch', 1, 'sha256', $5)`, repo, root, path, []string{"2:1.0-1", "3:1.0-1"}[i], [][]byte{hash(250), sum}[i])
	}
	row = hash(250)
	want("the row of the first root, of other bytes", "", "")
	for _, c := range []struct {
		typ          string
		sum          []byte
		pkg, version string
	}{
		{"sha256", sum, "listed", "2:1.0-1"},
		{"sha512", make([]byte, 64), "listed", "2:1.0-1"},
		{"sha1", make([]byte, 20), "listed", "2:1.0-1"},
		{"sha512", bytes.Repeat([]byte{1}, 64), "", ""},
		{"sha1", bytes.Repeat([]byte{1}, 20), "", ""},
	} {
		row = c.sum
		mustExec(t, admin, `UPDATE quader.rpm_remote_packages SET checksum_type = $2, checksum = $3 WHERE repo_id = $1 AND root = 'a'`, repo, c.typ, c.sum)
		want(fmt.Sprintf("a row of the %s %x", c.typ, c.sum[:1]), c.pkg, c.version)
	}
	mustExec(t, admin, `DELETE FROM quader.item_properties WHERE item_id = $1`, item)
	want("its version row beside the parsed rows", "tool", "1:1.0-1")
}

// debRemoteFacts: the facts of a remote's Debian package file (servefacts.DebRemote) name the package of the index row that lists the
// digest of the stored bytes; a row of other bytes leaves its digest and names nothing. One item and one row.
func debRemoteFacts(t *testing.T, admin *pgx.Conn, f *m2Fixture, qs *q.Queries) {
	t.Helper()
	repo, path := f.repo("deb-facts-remote", "deb", "remote"), "pool/tool.deb"
	sum, other := f.blob(), bytes.Repeat([]byte{250}, 32)
	f.item(repo, path, sum)
	mustExec(t, admin, `INSERT INTO quader.deb_remote_indexes (repo_id, dir, path, sha256, entries, generation, last_generation)
		VALUES ($1, 'dists/stable', 'main/binary-amd64/Packages', $2, 1, 1, 1)`, repo, other)
	mustExec(t, admin, `INSERT INTO quader.deb_remote_entries (repo_id, dir, index_path, generation, package, version, architecture, path, sha256, size)
		VALUES ($1, 'dists/stable', 'main/binary-amd64/Packages', 1, 'listed', '2:1.0', 'amd64', $2, $3, 1)`, repo, path, other)
	for _, c := range []struct {
		sum          []byte
		pkg, version string
	}{{other, "", ""}, {sum, "listed", "2:1.0"}} {
		mustExec(t, admin, `UPDATE quader.deb_remote_entries SET sha256 = $2 WHERE repo_id = $1`, repo, c.sum)
		rows, err := qs.GetLiveItem(context.Background(), q.GetLiveItemParams{RepoID: repo, Path: path, FactsKind: "deb_remote"})
		if err != nil || len(rows) != 1 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		if r := rows[0]; !r.FactDebRemoteKnown || !bytes.Equal(r.FactDebRemoteSha256, c.sum) || r.FactDebRemotePackage != c.pkg || r.FactDebRemoteVersion != c.version {
			t.Errorf("a row of %x: known %v, %x, %q %q; want %q %q", c.sum[:1], r.FactDebRemoteKnown, r.FactDebRemoteSha256[:1], r.FactDebRemotePackage, r.FactDebRemoteVersion, c.pkg, c.version)
		}
	}
}
