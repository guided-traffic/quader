//go:build integration

// Package conventions holds the checks of a list or a convention that need the migrated schema and no replica: the tables a
// purge of a retired repository treats, the registry of revision columns. Each reads the catalog of one clone of the template
// (testenv.MigratedDatabase) and runs in milliseconds; the area builds and runs in seconds, so every builder and every landing
// runs it beside the areas of their change (docs/developer/build-and-test.md). The checks stood in the areas upstream and
// postgres until 2026-11-23, where a landing whose builder had run other areas broke them in the pipeline (Q-ARCH-701). The
// conventions that need no database at all are unit tests (internal/formats/all, internal/app).
package conventions

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

// schema opens a migrated database of the test's own, with the search path at its schema.
func schema(t *testing.T) *pgx.Conn {
	t.Helper()
	name := "quader_conv_" + testenv.RandHex(5)
	testenv.MigratedDatabase(t, name)
	conn, err := pgx.Connect(context.Background(), testenv.PgDSN(t, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(context.Background(), "SET search_path TO quader"); err != nil {
		t.Fatal(err)
	}
	return conn
}

func text(t *testing.T, conn *pgx.Conn, sql string) string {
	t.Helper()
	var s string
	if err := conn.QueryRow(context.Background(), sql).Scan(&s); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return s
}

// purged and kept are the tables whose rows reference a repository by a cascading foreign key, as the purge of a retired well-known
// repository treats them (upstream_repository_purge of migration 00086, replaced last by 00120, Q-REPO-376, Q-CUR-111): content goes,
// configuration stays. A table a later migration adds fails this test until it is put into one of the lists and, when purged, into the function.
// withContent are the tables whose rows also cascade from the versions or files the purge deletes (package_versions, items), so they go
// with the content without a statement of their own (Q-STOR-553).
// What the purge does with the rows is TestR_REPO_067_ThePurgeOfARetiredRepository's (area upstream).
var (
	purged = []string{
		"ansible_collection_deprecations", "ansible_collection_versions", "ansible_doc_fetches", "ansible_import_tasks", "ansible_roles",
		"ansible_tombstones", "ansible_upstream_versions",
		"ansible_version_docs", "cargo_versions", "conda_builds", "conda_index_revisions", "conda_shards", "deb_binaries", "file_link", "deb_remote_files", "deb_remote_floors", "deb_remote_indexes", "deb_remote_releases", "deb_remote_signature_events", "deb_suites",
		"gomod_sumdb_records", "gomod_versions", "helm_index_revisions", "helm_remote_entries", "helm_versions",
		"items", "mirror_pending", "mirror_skipped", "mirror_state", "npm_packages", "npm_remote_packages", "npm_tombstones", "nuget_symbol_file",
		"nuget_tombstone", "nuget_version", "oci_manifests", "ollama_manifests", "packages", "pypi_files", "remote_cache_entries", "remote_download",
		"maven_builds", "maven_files", "remote_download_bulks", "remote_download_limits", "remote_examinations",
		"remote_cache_invalidations", "remote_check_fills", "remote_upstream_state", "remote_url_map", "repository_terms", "repository_usage", "signature_attachments", "signature_fetches",
		"signature_refusals", "status_badge", "tf_tombstones", "tf_versions", "trash_operations",
		"upload_sessions", "upstream_download_finished", "usage_bucket", "usage_daily_summary", "usage_limit_event", "vuln_finding",
		// The indexes an apk remote stored (formats/alpine.md R-APK-015, migration 00303).
		"apk_remote_indexes",
		// The snapshot of each root an RPM remote served; its packages' rows go with it (formats/rpm.md Q-RPM-55, migration 00304).
		"rpm_remote_roots",
		// The roots of rpm.paths an RPM remote's upstream answered 404 for (formats/rpm.md Q-RPM-70, migration 00306).
		"rpm_remote_absent_roots",
		// The gems of a RubyGems repository; their files cascade from them (formats/rubygems.md R-GEMS-014, migration 00313).
		"rubygems_gems",
		// The built index of a virtual RubyGems repository or a remote with delivery rules; its files cascade from it (formats/rubygems.md
		// R-GEMS-020, migration 00317).
		"rubygems_builds",
		// The versions a Composer remote stored and the abandoned marks its upstream's documents state (formats/composer.md R-COMPOSER-012,
		// R-COMPOSER-016, migration 00316).
		"composer_abandoned", "composer_versions",
		// The packages of a pub repository; their versions cascade from them (formats/pub.md R-PUB-007, migration 00319).
		"pub_packages",
		// The revisions of a Conan repository; their files cascade from them (formats/conan.md R-CONAN-011, migration 00323).
		"conan_revisions",
		// The tags an Ollama remote's lookups listed of each model (formats/ollama.md Q-OLL-76, migration 00326).
		"ollama_listed_tags",
		// The extensions of a VS Code extension repository, their versions cascading from them, and the check of each stored file
		// (formats/vsx.md R-VSX-013, migration 00328).
		"vsx_extensions", "vsx_files",
		// The releases of a Hex repository, and the packages and key lists a Hex remote reads of its upstream (formats/hex.md R-HEX-012,
		// R-HEX-016, migration 00332).
		"hex_key_lists", "hex_packages", "hex_releases",
	}
	kept = []string{
		// The architecture directories of a local or virtual apk repository, which no remote has (formats/alpine.md R-APK-009).
		"apk_index_dirs",
		// The spellings of a local CRAN repository's names and the revisions of its contrib directories, which no remote has: a remote's
		// index is its upstream's (formats/cran.md R-CRAN-003, R-CRAN-008, migration 00327).
		"cran_directories", "cran_names",
		"authz_policy_selector",
		// The pictures: the database refuses one of a repository of upstream (AI010, migration 00352).
		"avatars",
		"cleanup_rules",
		"endpoint_exposure_rule", "limit_assignment", "limit_ceiling",
		// The withheld indexes of a restore, of local and virtual repositories only (Q-ARCH-1534, migration 00343).
		"index_holds",
		"lock_names", "managed_marker", "namespace_claims", "ollama_remote_keys", "property_set_repositories",
		"remote_delivery_requests", "remote_delivery_rules", "remote_download_syncs", "repo_signing_keys", "repository_bastion", "repository_secrets", "service_account",
		// The roots of a local or virtual RPM repository and their attached documents, which no retired well-known upstream (a remote)
		// has (formats/rpm.md R-RPM-011, R-RPM-012).
		"rpm_root_files", "rpm_roots",
		"signature_releases", "tf_signing_keys", "upstream_account_credential",
		"virtual_deploy_targets", "virtual_members", "virtual_pin_rules",
	}
	withContent = []string{"cleanup_exceptions", "cleanup_marks"}
)

// TestR_REPO_067_EveryTableThatReferencesARepositoryIsPurgedOrKeptByADecision: the schema's cascading keys to repositories are the
// three lists above, the purge's function deletes from every purged one (Q-REPO-376), and every table of withContent cascades from
// package_versions and items as well (Q-STOR-553).
func TestR_REPO_067_EveryTableThatReferencesARepositoryIsPurgedOrKeptByADecision(t *testing.T) {
	conn := schema(t)
	got := strings.Split(text(t, conn, `SELECT string_agg(DISTINCT c.conrelid::regclass::text, ',' ORDER BY c.conrelid::regclass::text)
	                                    FROM pg_constraint c WHERE c.contype = 'f' AND c.confrelid = 'repositories'::regclass AND c.confdeltype = 'c'`), ",")
	for i := range got {
		got[i] = strings.TrimPrefix(got[i], "quader.")
	}
	want := slices.Sorted(slices.Values(slices.Concat(purged, kept, withContent)))
	if !slices.Equal(got, want) {
		t.Fatalf("tables with a cascading key to repositories\n got %v\nwant %v", got, want)
	}
	body := text(t, conn, "SELECT pg_get_functiondef('upstream_repository_purge(bigint)'::regprocedure)")
	for _, table := range purged {
		if !strings.Contains(body, "DELETE FROM "+table+" ") {
			t.Errorf("upstream_repository_purge does not purge %s", table)
		}
	}
	for _, table := range withContent {
		if text(t, conn, `SELECT count(*)::text FROM pg_constraint WHERE contype = 'f' AND confdeltype = 'c'
		                   AND conrelid = '`+table+`'::regclass AND confrelid IN ('package_versions'::regclass, 'items'::regclass)`) != "2" {
			t.Errorf("%s does not cascade from both package_versions and items", table)
		}
	}
}

// TestRevisionColumns: every bigint rev_seq, revision, epoch and *_version column of the schema is in the revision-column registry
// (meta.RegisterRevisionColumn). That the check finds a column a migration adds is the area postgres's (TestRevisionColumns there).
func TestRevisionColumns(t *testing.T) {
	conn := schema(t)
	missing, err := postgres.CheckRevisionColumns(context.Background(), conn, "quader", meta.DefaultRevisionRegistry())
	if err != nil || len(missing) != 0 {
		t.Fatalf("unregistered: %v, %v", missing, err)
	}
	if !meta.IsRevisionColumn("packages", "rev_seq") || !meta.IsRevisionColumn("cluster_epoch", "epoch") {
		t.Fatal("packages.rev_seq and cluster_epoch.epoch are the first revision columns")
	}
}
