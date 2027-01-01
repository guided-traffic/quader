package store

import (
	"context"
	"fmt"

	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// RPMPackage is a package of a repository as a remote's parsed rows or its stored versions name it, with the path of its file, a remote's
// upstream URL and the ecosystem the repository is matched in. The key it is matched under is the leaf internal/formats/rpm/advisorykey's.
type RPMPackage struct {
	Name, EVR, Path, Upstream, Ecosystem string
}

// RPMMissAt returns the package the parsed rows of a remote name for a path, without a name and an <EVR> when no row names it
// (formats/rpm.md Q-RPM-83): the row of the first root, which the fill of the path stores the file by.
func (e *Eval) RPMMissAt(ctx context.Context, repoID int64, path string) (RPMPackage, error) {
	rows, err := e.qs.VulnRPMMissAt(ctx, q.VulnRPMMissAtParams{RepoID: repoID, Path: path})
	if err != nil {
		return RPMPackage{}, fmt.Errorf("rpm miss row: %w", err)
	}
	out := RPMPackage{Path: path}
	for _, r := range rows {
		out.Name, out.EVR, out.Upstream, out.Ecosystem = r.Name, r.Evr, r.Upstream, rpmkey.EcosystemOf(r.Distribution, r.Upstream)
	}
	return out, nil
}

// RPMMissVersions returns the package under every <EVR> and path the parsed rows of a remote list for a version named without a path
// (formats/rpm.md R-RPM-027).
func (e *Eval) RPMMissVersions(ctx context.Context, repoID int64, name, version string) ([]RPMPackage, error) {
	rows, err := e.qs.VulnRPMMissVersions(ctx, q.VulnRPMMissVersionsParams{RepoID: repoID, Name: name, Version: version})
	if err != nil {
		return nil, fmt.Errorf("rpm miss versions: %w", err)
	}
	out := make([]RPMPackage, len(rows))
	for i, r := range rows {
		out[i] = RPMPackage{Name: name, EVR: r.Evr, Path: r.Path, Upstream: r.Upstream, Ecosystem: rpmkey.EcosystemOf(r.Distribution, r.Upstream)}
	}
	return out, nil
}

// RPMFile is the path of a live package file of a stored version, a remote's upstream URL and the ecosystem its repository is matched in.
type RPMFile struct {
	VersionID                 int64
	Path, Upstream, Ecosystem string
}

// RPMVersionFiles returns the live package files of the versions, in one statement however many.
func (e *Eval) RPMVersionFiles(ctx context.Context, versionIDs []int64) ([]RPMFile, error) {
	rows, err := e.qs.VulnRPMVersionFacts(ctx, nonNilInt(versionIDs))
	if err != nil {
		return nil, fmt.Errorf("rpm version facts: %w", err)
	}
	out := make([]RPMFile, len(rows))
	for i, r := range rows {
		out[i] = RPMFile{VersionID: r.VersionID, Path: r.Path, Upstream: r.Upstream, Ecosystem: rpmkey.EcosystemOf(r.Distribution, r.Upstream)}
	}
	return out, nil
}

// RPMHolderFiles returns the paths of the live package files of the holders (versions of RPM repositories), by holder; a holder of another
// repository, or without a live file, is absent. One statement however many holders (R-VULN-039).
func (a *API) RPMHolderFiles(ctx context.Context, holders []Candidate) (map[Candidate][]RPMPackage, error) {
	out := map[Candidate][]RPMPackage{}
	if len(holders) == 0 {
		return out, nil
	}
	repos, names, versions := holderArrays(holders)
	var rows []q.VulnRPMHolderFactsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnRPMHolderFacts(ctx, q.VulnRPMHolderFactsParams{RepoIds: repos, Names: names, Versions: versions})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("rpm holder files: %w", err)
	}
	for _, r := range rows {
		k := Candidate{RepoID: r.RepoID, Package: r.Name, Version: r.Version}
		out[k] = append(out[k], RPMPackage{Name: r.Name, EVR: r.Version, Path: r.Path, Upstream: r.Upstream, Ecosystem: rpmkey.EcosystemOf(r.Distribution, r.Upstream)})
	}
	return out, nil
}

// RPMRepositoryPlaces returns where the live packages of the RPM repositories stand, by repository, each place once: the directory as Path and,
// as EVR, a stand-in that ends as the packages' <EVR>s end from the tag of their distribution on, which names the same major release. A
// repository that holds none is absent. One statement however many repositories (R-VULN-021, Q-VULN-346).
func (a *API) RPMRepositoryPlaces(ctx context.Context, repos []int64) (map[int64][]RPMPackage, error) {
	out := map[int64][]RPMPackage{}
	if len(repos) == 0 {
		return out, nil
	}
	var rows []q.VulnRPMRepositoryFactsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnRPMRepositoryFacts(ctx, repos)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("rpm repository places: %w", err)
	}
	for _, r := range rows {
		out[r.RepoID] = append(out[r.RepoID], RPMPackage{EVR: "0-0" + r.EvrEnd, Path: r.Dir, Upstream: r.Upstream, Ecosystem: rpmkey.EcosystemOf(r.Distribution, r.Upstream)})
	}
	return out, nil
}
