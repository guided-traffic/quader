package store

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reads of what an apk package is matched under (R-VULN-009, formats/alpine.md R-APK-023): an advisory of Alpine names a source
// package in one release branch, a stored package file has an origin and stands in a directory whose path, after a remote's upstream URL,
// names the branch. The store returns the raw facts; the branch and the key are the leaf internal/formats/apk/advisorykey's.

// ApkFile is one live package file of a stored version, or one upstream index row of a remote miss: its directory, its origin ("" for
// none) and the repository's upstream URL ("" for a local repository).
type ApkFile struct {
	VersionID             int64
	Dir, Origin, Upstream string
}

// ApkVersionFiles returns the live package files of the versions, in one statement however many.
func (e *Eval) ApkVersionFiles(ctx context.Context, versionIDs []int64) ([]ApkFile, error) {
	rows, err := e.qs.VulnApkVersionFacts(ctx, nonNilInt(versionIDs))
	if err != nil {
		return nil, fmt.Errorf("apk version facts: %w", err)
	}
	out := make([]ApkFile, len(rows))
	for i, r := range rows {
		out[i] = ApkFile{VersionID: r.VersionID, Dir: r.Dir, Origin: r.Origin, Upstream: r.Upstream}
	}
	return out, nil
}

// ApkStoredNames returns the stored package names the source packages concern: the packages built from them and a package named like
// one.
func (e *Eval) ApkStoredNames(ctx context.Context, origins []string) ([]string, error) {
	names, err := e.qs.VulnApkStoredNames(ctx, nonNil(origins))
	if err != nil {
		return nil, fmt.Errorf("apk stored names: %w", err)
	}
	return names, nil
}

// ApkMissEntries returns the upstream's index rows of the package and version of a remote miss.
func (e *Eval) ApkMissEntries(ctx context.Context, repoID int64, name, version string) ([]ApkFile, error) {
	rows, err := e.qs.VulnApkMissFacts(ctx, q.VulnApkMissFactsParams{RepoID: repoID, Name: name, Version: version})
	if err != nil {
		return nil, fmt.Errorf("apk miss facts: %w", err)
	}
	out := make([]ApkFile, len(rows))
	for i, r := range rows {
		out[i] = ApkFile{Dir: r.Dir, Origin: r.Origin, Upstream: r.Upstream}
	}
	return out, nil
}

// ApkDirs are the directories that hold a holder's or a repository's live package files, and the repository's upstream URL.
type ApkDirs struct {
	Upstream string
	Dirs     []string
}

// ApkHolderDirs returns the directories of the live package files of the holders (versions of apk repositories), by holder; a holder of
// another format, or without a live file, is absent. One statement however many holders (R-VULN-039).
func (a *API) ApkHolderDirs(ctx context.Context, holders []Candidate) (map[Candidate]ApkDirs, error) {
	out := map[Candidate]ApkDirs{}
	if len(holders) == 0 {
		return out, nil
	}
	repos, names, versions := holderArrays(holders)
	var rows []q.VulnApkHolderFactsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnApkHolderFacts(ctx, q.VulnApkHolderFactsParams{RepoIds: repos, Names: names, Versions: versions})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("apk holder dirs: %w", err)
	}
	for _, r := range rows {
		k := Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version}
		d := out[k]
		d.Upstream, d.Dirs = r.Upstream, append(d.Dirs, r.Dir)
		out[k] = d
	}
	return out, nil
}

// ApkRepositoryDirs returns the directories of the apk repositories that hold a live package, by repository; a repository that holds none
// is absent. One statement however many repositories (R-VULN-021, Q-VULN-346).
func (a *API) ApkRepositoryDirs(ctx context.Context, repos []int64) (map[int64]ApkDirs, error) {
	out := map[int64]ApkDirs{}
	if len(repos) == 0 {
		return out, nil
	}
	var rows []q.VulnApkRepositoryDirsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnApkRepositoryDirs(ctx, repos)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("apk repository dirs: %w", err)
	}
	for _, r := range rows {
		d := out[r.RepoID]
		d.Upstream, d.Dirs = r.Upstream, append(d.Dirs, r.Dir)
		out[r.RepoID] = d
	}
	return out, nil
}
