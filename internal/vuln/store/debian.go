package store

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reads of what a Debian package is matched under (R-VULN-009, formats/debian.md Q-DEB-149): an advisory of Debian names a source
// package in one release, a stored package file is a binary package listed in suites. The store returns the raw facts; the release a
// suite stands for and the source a Source field names are the leaf internal/formats/deb/advisorykey's.

// DebFile is one live package file of a stored version: its Source field as written (empty for none, which names the package
// itself) and the suites it is listed in.
type DebFile struct {
	VersionID int64
	Source    string
	Suites    []string
}

// DebVersionFiles returns the live package files of the versions, in one statement however many.
func (e *Eval) DebVersionFiles(ctx context.Context, versionIDs []int64) ([]DebFile, error) {
	rows, err := e.qs.VulnDebVersionFacts(ctx, nonNilInt(versionIDs))
	if err != nil {
		return nil, fmt.Errorf("debian version facts: %w", err)
	}
	out := make([]DebFile, len(rows))
	for i, r := range rows {
		out[i] = DebFile{VersionID: r.VersionID, Source: r.Source, Suites: r.Suites}
	}
	return out, nil
}

// DebStoredNames returns the stored package names the source packages concern: the binaries built from them and a package named
// like one.
func (e *Eval) DebStoredNames(ctx context.Context, sources []string) ([]string, error) {
	names, err := e.qs.VulnDebStoredNames(ctx, nonNil(sources))
	if err != nil {
		return nil, fmt.Errorf("debian stored names: %w", err)
	}
	return names, nil
}

// DebMissEntry is one upstream index row of a version a remote miss names: the version with its epoch, the Source field and the
// suite of its index (empty outside dists/).
type DebMissEntry struct {
	Version, Source, Suite string
}

// DebMissEntries returns the upstream's index rows of the package and version of a remote miss; the version is the file name's,
// without an epoch.
func (e *Eval) DebMissEntries(ctx context.Context, repoID int64, pkg, version string) ([]DebMissEntry, error) {
	rows, err := e.qs.VulnDebMissFacts(ctx, q.VulnDebMissFactsParams{RepoID: repoID, Package: pkg, Version: version})
	if err != nil {
		return nil, fmt.Errorf("debian miss facts: %w", err)
	}
	out := make([]DebMissEntry, len(rows))
	for i, r := range rows {
		out[i] = DebMissEntry{Version: r.Version, Source: r.Source, Suite: r.Suite}
	}
	return out, nil
}

// DebHolderSuites returns the suites the live package files of the holders (versions of Debian repositories) are listed in, by
// holder; a holder of another format, or without a live file, is absent. One statement however many holders (R-VULN-039).
func (a *API) DebHolderSuites(ctx context.Context, holders []Candidate) (map[Candidate][]string, error) {
	out := map[Candidate][]string{}
	if len(holders) == 0 {
		return out, nil
	}
	repos, names, versions := holderArrays(holders)
	var rows []q.VulnDebHolderFactsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnDebHolderFacts(ctx, q.VulnDebHolderFactsParams{RepoIds: repos, Names: names, Versions: versions})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("debian holder suites: %w", err)
	}
	for _, r := range rows {
		k := Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version}
		out[k] = append(out[k], r.Suites...)
	}
	return out, nil
}

// DebRepositorySuites returns the suites of the Debian repositories that list a live package file, by repository; a repository that lists
// none is absent. One statement however many repositories (R-VULN-021, Q-VULN-346).
func (a *API) DebRepositorySuites(ctx context.Context, repos []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(repos) == 0 {
		return out, nil
	}
	var rows []q.VulnDebRepositorySuitesRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnDebRepositorySuites(ctx, repos)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("debian repository suites: %w", err)
	}
	for _, r := range rows {
		out[r.RepoID] = append(out[r.RepoID], r.Suite)
	}
	return out, nil
}
