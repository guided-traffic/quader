//go:build integration

package ansibleremote

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_045_TheCleanupsStatementsTakeTheRowsOfWhatTheRemoteDoesNotHold: the statements by which the cache cleanup drops the rows of
// the Galaxy documents it removes (storage.md R-STOR-045, formats/ansible.md Q-ANS-162), run against PostgreSQL through the data port. A
// collection whose archive is cached keeps its deprecation flag, the digest its version document announced, its documentation and its
// fetch row; a collection the remote holds nothing of loses them. A role the remote holds no version of loses its README with its content
// document and its row with its lookup, matched without case as the upstream does, unless its own document is stored; a role whose archive
// is cached keeps both. The rows besides those the fills wrote are written by statement. Integration, about 3 s beside the stack: one
// collection archive and one role archive of the stub, a few hundred bytes each.
func TestR_STOR_045_TheCleanupsStatementsTakeTheRowsOfWhatTheRemoteDoesNotHold(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	repo := e.fresh()
	id := e.repoID(repo)
	// Held: the archive of acme.base 1.0.0 and the role geerlingguy.pip 2.0.0 (id 16), each a live item and version. Unheld: acme.gone,
	// which the remote never fetched, and the role acme.rolex (id 17), which only a lookup found.
	for _, p := range []string{
		"v3/artifacts/collections/acme-base-1.0.0.tar.gz", "v1/roles/?owner__username=geerlingguy&name=pip",
		"v1/roles/16/versions/?page_size=50", "v1/roles/archives/16/2.0.0.tar.gz", "v1/roles/?owner__username=acme&name=rolex",
	} {
		if a := e.get(r, repo, p); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.300s", p, a.Status, a.Body)
		}
	}
	// The held role's archive queued its README; no replica runs jobs, so the README written below stays.
	eventually(t, 10*time.Second, "the README of the held role queued", func() bool {
		return e.st.Text(`SELECT readme_state FROM ansible_roles WHERE repo_id = $1 AND role_id = '16'`, id) == "queued"
	})
	e.st.Exec(`INSERT INTO ansible_upstream_versions (repo_id, name, version, sha256, size)
		VALUES ($1, 'acme.base', '1.0.0', $2, 1), ($1, 'acme.gone', '1.0.0', $2, 1) ON CONFLICT DO NOTHING`, id, make([]byte, 32))
	e.st.Exec(`INSERT INTO ansible_collection_deprecations (repo_id, name) VALUES ($1, 'acme.base'), ($1, 'acme.gone') ON CONFLICT DO NOTHING`, id)
	e.st.Exec(`INSERT INTO ansible_doc_fetches (repo_id, name, version, state)
		VALUES ($1, 'acme.base', '1.0.0', 'none'), ($1, 'acme.gone', '1.0.0', 'none') ON CONFLICT DO NOTHING`, id)
	e.st.Exec(`INSERT INTO ansible_version_docs (repo_id, name, version, source, generator, entry_count, total_bytes)
		VALUES ($1, 'acme.base', '1.0.0', 'upstream', 0, 0, 0), ($1, 'acme.gone', '1.0.0', 'upstream', 0, 0, 0) ON CONFLICT DO NOTHING`, id)
	e.st.Exec(`UPDATE ansible_roles SET readme_state = 'available', readme_html = '<p>readme</p>' WHERE repo_id = $1`, id)

	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "ansibleremote", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	st, err := ansibledata.New(ansibledata.Options{DB: db, Recorder: noEvents{}})
	if err != nil {
		t.Fatal(err)
	}
	// The flag of a collection the remote holds raises the collection's revision when it comes or goes, and never when it stays as it is
	// (R-ANS-060, bastion.md R-BAS-105); the flag of a collection it holds no version of raises nothing.
	revision := e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = 'acme.base'`, id)
	for i, deprecated := range []bool{true, false, false, true, true} {
		for _, name := range []string{"acme.base", "acme.gone"} {
			if err := st.SetUpstreamDeprecated(context.Background(), nil, id, name, deprecated); err != nil {
				t.Fatal(err)
			}
		}
		want := revision + []int64{0, 1, 1, 2, 2}[i]
		if got := e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = 'acme.base'`, id); got != want {
			t.Errorf("the collection's revision is %d after the flag's write %d (%v), want %d", got, i+1, deprecated, want)
		}
	}
	drop := func(d rows.RemovedDocuments) {
		t.Helper()
		if err := db.InTx(context.Background(), func(tx meta.Tx) error { return st.DropDocuments(context.Background(), tx, id, d) }); err != nil {
			t.Fatal(err)
		}
	}
	readme := func(role string) string {
		return e.st.Text(`SELECT coalesce((SELECT readme_state FROM ansible_roles WHERE repo_id = $1 AND role_id = $2), 'no row')`, id, role)
	}

	vs := []rows.VersionKey{{Name: "acme.base", Version: "1.0.0"}, {Name: "acme.gone", Version: "1.0.0"}}
	drop(rows.RemovedDocuments{Collections: []string{"acme.base", "acme.gone"}, Versions: vs, Docs: vs, Contents: []string{"16", "17"}})
	for _, table := range []string{"ansible_collection_deprecations", "ansible_upstream_versions", "ansible_version_docs", "ansible_doc_fetches"} {
		count := func(name string) int64 {
			return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1 AND name = $2`, id, name)
		}
		if held, gone := count("acme.base"), count("acme.gone"); held != 1 || gone != 0 {
			t.Errorf("%s: %d rows of the held collection (want 1), %d of the unheld one (want 0)", table, held, gone)
		}
	}
	if s := readme("17"); s != "none" {
		t.Errorf("the README of the unheld role after its content document went: %s, want none", s)
	}
	lookups := rows.RemovedDocuments{Lookups: []rows.RoleLookup{{Owner: "GeerlingGuy", Name: "PIP"}, {Owner: "ACME", Name: "RoleX"}}}
	// The entry of the lookup stands for the role's own document, which gives its facts too.
	e.st.Exec(`UPDATE remote_cache_entries SET path = 'roles/17/role.json', variant = 'doc' WHERE repo_id = $1 AND variant = 'owner=acme&name=rolex'`, id)
	drop(lookups)
	if s := readme("17"); s != "none" {
		t.Errorf("the unheld role whose own document is stored after its lookup went: %s, want its row", s)
	}
	e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND path = 'roles/17/role.json'`, id)
	drop(lookups)
	if s := readme("17"); s != "no row" {
		t.Errorf("the unheld role after its lookup went: %s, want no row", s)
	}
	if s := readme("16"); s != "available" {
		t.Errorf("the held role after its content document and its lookup went: %s, want its row with the README", s)
	}
}

// TestR_ANS_043_ARemovedArchiveTakesTheDocumentationOnlyOnceTheDocumentIsGone: the removal of a cached archive through the item store, run
// against PostgreSQL. While the docs-blob document of its version is stored the documentation stays, for the next request for the document
// writes no row again; once the document went before the archive, the archive's removal takes the rows, the digest its version document
// announced with them when that document is gone too. Integration, about 1 s beside the stack: one archive of the stub of a few hundred
// bytes, fetched in two repositories, and its version and docs-blob documents.
func TestR_ANS_043_ARemovedArchiveTakesTheDocumentationOnlyOnceTheDocumentIsGone(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	const archive = "collections/acme/tools/acme-tools-1.0.0.tar.gz"
	for _, tc := range []struct {
		name string
		gone bool // the documents went before the archive
		want int64
	}{
		{name: "R-ANS-043 the documents are stored", want: 1},
		{name: "R-ANS-043 the documents went before", gone: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.at(t)
			repo := e.fresh()
			id := e.repoID(repo)
			for _, p := range []string{"v3/collections/acme/tools/versions/1.0.0/", docsPath, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"} {
				if a := e.get(r, repo, p); a.Status != http.StatusOK {
					t.Fatalf("%s: %d %.300s", p, a.Status, a.Body)
				}
			}
			count := func(table string) int64 {
				return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1 AND name = 'acme.tools' AND version = '1.0.0'`, id)
			}
			eventually(t, 10*time.Second, "the rows of the documentation and the digest", func() bool {
				return count("ansible_version_docs") == 1 && count("ansible_upstream_versions") == 1
			})
			if tc.gone {
				e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata'`, id)
			}
			if a := e.st.Do(r, http.MethodDelete, "/files/"+project+"/"+repo+"/"+archive, e.admin, nil); a.Status/100 != 2 {
				t.Fatalf("the removal of the archive: %d %.300s", a.Status, a.Body)
			}
			if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, id, archive); n != 0 {
				t.Fatal("the archive is still there")
			}
			for _, table := range []string{"ansible_version_docs", "ansible_upstream_versions"} {
				if n := count(table); n != tc.want {
					t.Errorf("%s: %d rows, want %d", table, n, tc.want)
				}
			}
		})
	}
}

// TestR_ANS_018_WhatARemoteKeepsOfAVersionGoesWithWhatItWasReadFrom: the removal of a remote's cached archives through the item store, run
// against PostgreSQL. The version leaves the package lists with its archive. The upstream's deprecation of a collection, the facts of a
// role and its README go in the same transaction when the documents they were read from went before; while those are stored they stay, for
// the next request for a stored document writes no row again. An archive fetched again brings every one of them back, the documentation
// whose stored document had gone while the version document stayed too, and the README of a role whose content document had stayed.
// Integration, about 8 s beside the stack: one collection archive and one role archive of the stub, a few hundred bytes each, in three
// repositories.
func TestR_ANS_018_WhatARemoteKeepsOfAVersionGoesWithWhatItWasReadFrom(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	const versionDoc, archive = "v3/collections/acme/tools/versions/1.0.0/", "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"
	for _, tc := range []struct {
		name string
		gone string // the stored documents that went before the archives, a condition on their entries
		// What stays once the archives went: the flag, the role's facts, its README, the documentation.
		flag, facts, readme, docs int64
	}{
		{name: "R-ANS-018 the documents went before", gone: "true"},
		{name: "R-ANS-018 the documents are stored", gone: "false", flag: 1, facts: 1, readme: 1, docs: 1},
		{name: "R-ANS-018 the lookup and the docs-blob document went before", gone: "path LIKE 'roles/lookup.json' OR path LIKE '%/docs/%'", flag: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.at(t)
			repo := e.fresh()
			id := e.repoID(repo)
			install := func() {
				t.Helper()
				for _, p := range []string{"v3/collections/acme/tools/", versionDoc, archive} {
					if a := e.get(r, repo, p); a.Status != http.StatusOK {
						t.Fatalf("%s: %d %.300s", p, a.Status, a.Body)
					}
				}
				e.installRole(r, repo)
			}
			// state is the rows of the flag, the facts, the README and the documentation.
			state := func() [4]int64 {
				return [4]int64{
					e.st.Number(`SELECT count(*) FROM ansible_collection_deprecations WHERE repo_id = $1`, id),
					e.st.Number(`SELECT count(*) FROM ansible_roles WHERE repo_id = $1`, id),
					e.st.Number(`SELECT count(*) FROM ansible_roles WHERE repo_id = $1 AND readme_state = 'available' AND readme_html <> ''`, id),
					e.st.Number(`SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1`, id),
				}
			}
			listed := func() int {
				a := e.st.Do(api, http.MethodGet, "/api/v1/packages?format=ansible&repository="+project+"/"+repo, e.admin, nil)
				if a.Status != http.StatusOK {
					t.Fatalf("the list: %d %.300s", a.Status, a.Body)
				}
				return len(listOf(a.JSON(t)["items"]))
			}
			install()
			// The stub deprecates no collection: the flag is written as the fill of a document that says so writes it, once the job of the
			// archive's fill, which records the stub's word, has run.
			eventually(t, 30*time.Second, "the jobs of the archives", func() bool {
				s := state()
				return s[1] == 1 && s[2] == 1 && s[3] == 1 &&
					e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-remote-describe' AND state IN ('queued', 'running')`) == 0
			})
			e.st.Exec(`INSERT INTO ansible_collection_deprecations (repo_id, name) VALUES ($1, 'acme.tools') ON CONFLICT DO NOTHING`, id)
			if n := listed(); n != 2 {
				t.Fatalf("%d packages listed, want the collection and the role", n)
			}

			e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata' AND (`+tc.gone+`)`, id)
			if got := state(); got != [4]int64{1, 1, 1, 1} {
				t.Fatalf("while the archives are cached: flag, facts, README, documentation = %v, want one each", got)
			}
			for _, p := range []string{"collections/acme/tools/acme-tools-1.0.0.tar.gz", "roles/16/2.0.0.tar.gz"} {
				if a := e.st.Do(r, http.MethodDelete, "/files/"+project+"/"+repo+"/"+p, e.admin, nil); a.Status/100 != 2 {
					t.Fatalf("the removal of %s: %d %.300s", p, a.Status, a.Body)
				}
			}
			if n := listed(); n != 0 {
				t.Errorf("%d packages listed without an archive, want none", n)
			}
			if got, want := state(), [4]int64{tc.flag, tc.facts, tc.readme, tc.docs}; got != want {
				t.Errorf("after the removal of the archives: flag, facts, README, documentation = %v, want %v", got, want)
			}

			install()
			eventually(t, 30*time.Second, "the facts, the README and the documentation of the archives fetched again", func() bool {
				s := state()
				return s[1] == 1 && s[2] == 1 && s[3] == 1
			})
			if n := listed(); n != 2 {
				t.Errorf("%d packages listed after the second install, want 2", n)
			}
		})
	}
}

// noEvents is the audit recorder of a data port whose statements write no event.
type noEvents struct{}

func (noEvents) RecordTx(context.Context, meta.Tx, audit.Event) error { return nil }
func (noEvents) Record(context.Context, audit.Event)                  {}
