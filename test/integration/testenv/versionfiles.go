package testenv

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
)

// A cleanup rule removes a version of a package by removing the files linked to it (items.version_id, the links PackageWriter.InsertVersion
// and LinkItem write) through the item store, in one transaction, as the system actor "cleanup" with no request; the format's storage hook
// keeps its documents consistent (storage.md R-STOR-018). These helpers select and remove the files of a version the same way, so that
// a test of a format can show what such a removal leaves.

// VersionFiles answers the paths of the live files that the version of the package in the repository ("<project>/<key>" or a bare key
// of [DefaultProject]) links through items.version_id, sorted: the files a cleanup rule removes with the version.
func (s *Stack) VersionFiles(repo, pkg, version string) []string {
	s.tb.Helper()
	project, key := splitName(repo)
	var out []string
	s.Query(`SELECT i.path FROM items i
		JOIN package_versions v ON v.id = i.version_id AND v.trashed_at IS NULL
		JOIN packages p ON p.id = v.package_id
		JOIN repositories r ON r.id = p.repo_id AND r.id = i.repo_id
		JOIN project pr ON pr.id = r.project_id
		WHERE pr.key = $1 AND r.key = $2 AND p.name = $3 AND v.version = $4 AND i.kind = 'file' AND i.trashed_at IS NULL
		ORDER BY i.path`, func(rs pgx.Rows) error {
		var p string
		if err := rs.Scan(&p); err != nil {
			return err
		}
		out = append(out, p)
		return nil
	}, project, key, pkg, version)
	return out
}

// LinkedVersions answers every live file of the repository whose path starts with prefix, with the version its item links ("" for
// none).
func (s *Stack) LinkedVersions(repo, prefix string) map[string]string {
	s.tb.Helper()
	project, key := splitName(repo)
	out := map[string]string{}
	s.Query(`SELECT i.path, COALESCE(v.version, '') FROM items i
		JOIN repositories r ON r.id = i.repo_id
		JOIN project pr ON pr.id = r.project_id
		LEFT JOIN package_versions v ON v.id = i.version_id
		WHERE pr.key = $1 AND r.key = $2 AND i.kind = 'file' AND i.trashed_at IS NULL AND starts_with(i.path, $3)`, func(rs pgx.Rows) error {
		var p, v string
		if err := rs.Scan(&p, &v); err != nil {
			return err
		}
		out[p] = v
		return nil
	}, project, key, prefix)
	return out
}

// RemoveAsCleanup removes the files at the paths of the repository through the item store of replica r, in one transaction of the
// stack's database, as the system actor "cleanup" with no request: the removal a cleanup rule makes of a version. The error is the
// removal's, so a test can assert a refusal.
func (s *Stack) RemoveAsCleanup(r *Replica, repo string, paths []string) error {
	s.tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	project, key := splitName(repo)
	rp, err := r.App.Repositories().ByName(ctx, qname.Repo{Project: project, Key: key})
	if err != nil {
		return err
	}
	db, err := postgres.Open(ctx, s.pg, "it-cleanup", meta.RoleWeb, Quiet())
	if err != nil {
		return err
	}
	defer db.Close()
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	return db.InTx(ctx, func(tx meta.Tx) error {
		return r.App.Items().RemoveIn(ctx, tx, items.RemoveSpec{Repo: items.RepoOf(rp), Paths: sorted, Actor: audit.Actor{Kind: "system", Name: "cleanup"}})
	})
}
