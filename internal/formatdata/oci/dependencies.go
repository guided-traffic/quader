package oci

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/qname"
)

// Who depends on a Helm chart of an OCI repository (api-and-ui.md R-API-086, formats/oci.md R-OCI-042, Q-OCI-13060): a chart names a
// dependency by the address of a registry (`repository: oci://<host>/<path>`), a package of Quader is an image name. A dependency at an
// address of this installation is recorded as the image name the address leads to, in the transaction that settles what a tag holds: a
// push, a copy, or the job that reads a configuration stored after its manifest. A dependency anywhere else is no row.

// Registry reads the host of a registry address (`quader.example.com`, `127.0.0.1:8443`) against the endpoints of the installation: ours
// says that it is the address of one, bound is the repository the host's root is bound to (host_roots, R-EP-006), zero for none.
type Registry func(host string) (ours bool, bound qname.Repo)

// ociScheme is the only form Helm reads as a registry's address.
const ociScheme = "oci://"

// address is a dependency's repository at a host of the installation, split at the host.
type address struct {
	path  string
	bound qname.Repo
}

// readAddress reads the repository of a dependency; ok is false for one that is not at a registry of the installation, and for one no
// repository has (an empty segment, which Helm refuses).
func (r Registry) readAddress(repository string) (a address, ok bool) {
	rest, ok := strings.CutPrefix(repository, ociScheme)
	if !ok {
		return a, false
	}
	host, path, _ := strings.Cut(rest, "/")
	ours, bound := r(host)
	if !ours || (path == "" && bound.IsZero()) || (path != "" && slices.Contains(strings.Split(path, "/"), "")) {
		return a, false
	}
	return address{path: path, bound: bound}, true
}

// imageName is the image name of the chart at the address (R-OCI-001, R-OCI-029): on a host bound to a repository of the format the path
// is below that repository, on every other it starts with the project's and the repository's key. ok is false for a path that names no
// repository.
func (a address) imageName(chart string, boundHolds bool) (name string, ok bool) {
	below := a.path
	if !boundHolds {
		parts := strings.SplitN(a.path, "/", 3)
		if len(parts) < 2 {
			return "", false
		}
		if _, err := qname.ParseRepo(parts[0] + "/" + parts[1]); err != nil {
			return "", false
		}
		below = strings.Join(parts[2:], "/")
	}
	if below == "" {
		return chart, true
	}
	return below + "/" + chart, true
}

// chartNames are the rows of a chart's dependencies: the chart by its name (an alias names the subchart's place, not the chart), the range
// its version as written. holds says whether a host's bound repository exists and is of the format.
func (r Registry) chartNames(deps []rows.ChartDependency, holds func(qname.Repo) (bool, error)) ([]dependents.Dependency, error) {
	var out []dependents.Dependency
	for _, d := range deps {
		a, ok := r.readAddress(d.Repository)
		if !ok || d.Name == "" {
			continue
		}
		bound := false
		if !a.bound.IsZero() {
			var err error
			if bound, err = holds(a.bound); err != nil {
				return nil, err
			}
		}
		if name, ok := a.imageName(d.Name, bound); ok {
			out = append(out, dependents.Dependency{Name: name, Range: d.Version})
		}
	}
	return out, nil
}

// DependencySource reads the dependencies of the charts OCI tags point at from the configurations kept with their manifests (R-API-086),
// for the port's own writes and the task describe.
func DependencySource(r Registry) dependents.Source {
	return func(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
		rs, err := qs.OCIChartDependencies(ctx, versionIDs)
		if err != nil {
			return nil, err
		}
		holds := func(repo qname.Repo) (bool, error) {
			found, err := qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: repo.Project, Key: repo.Key})
			return len(found) == 1 && found[0].Format == "oci", err
		}
		out := make(map[int64][]dependents.Dependency, len(rs))
		for _, row := range rs {
			var deps []rows.ChartDependency
			if err := json.Unmarshal(row.Dependencies, &deps); err != nil {
				return nil, err
			}
			if out[row.VersionID], err = r.chartNames(deps, holds); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
}

// PutDependencies implements the port: it writes the dependencies of the versions of the name whose tag holds the manifest, of tag alone
// when it is not empty, under the lock of the name's package row, which the caller holds. A port without the installation's addresses (a
// restore's replay) writes nothing and marks nothing: the task describe reads those versions.
func (s *Store) PutDependencies(ctx context.Context, tx meta.Tx, repoID int64, name, tag string, manifest [32]byte) error {
	if s.o.Registry == nil {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return s.putDependencies(ctx, qs, q.OCIVersionsToDependParams{RepoID: repoID, Name: name, Tag: tag, ManifestDigest: manifest[:]})
}

func (s *Store) putDependencies(ctx context.Context, qs *q.Queries, of q.OCIVersionsToDependParams) error {
	ids, err := qs.OCIVersionsToDepend(ctx, of)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := dependents.PutFrom(ctx, qs, id, DependencySource(s.o.Registry)); err != nil {
			return err
		}
	}
	return nil
}
