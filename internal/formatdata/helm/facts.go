package helm

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// What the Helm format reads of a stored chart version beyond its index entry (formats/helm.md R-HELM-012, R-HELM-021, R-HELM-022): the
// runtime and the dependencies its Chart.yaml declares, the statements of the package screens over the version's attributes and its
// archive, and the deprecation set through the platform (queries/helm_view.sql).

// BlobReader opens a stored blob whole, verified against its digest; the composition root binds the blob store.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Runtimes reads the runtime a chart version declares (R-VULN-038, R-HELM-022): its kubeVersion, a constraint over Kubernetes' releases
// as Helm reads it (github.com/Masterminds/semver/v3), as written. None declares none, and neither does a text the library does not read.
func Runtimes(kubeVersion string) []runtimes.Need {
	declared := strings.TrimSpace(kubeVersion)
	if declared == "" {
		return nil
	}
	if _, err := version.ParseConstraint(declared); err != nil {
		return nil
	}
	return []runtimes.Need{{Product: runtimeeol.ProductKubernetes, Declared: declared}}
}

// Dependency is a dependency of a chart as its facts keep it: Chart.yaml's, or requirements.yaml's where the chart has one.
type Dependency struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Repository string `json:"repository"`
}

// Dependencies reads the charts a version depends on (R-API-086, R-HELM-022): one row per dependency, the chart by its name (an alias
// names the subchart's place, not the chart), the range its version constraint as written. A dependency at oci:// is a chart of the
// format oci and one at file:// a directory of the chart itself: neither names a chart of a chart repository, so neither is a row.
func Dependencies(deps []Dependency) []dependents.Dependency {
	var out []dependents.Dependency
	for _, d := range deps {
		repo := strings.ToLower(strings.TrimSpace(d.Repository))
		if d.Name == "" || strings.HasPrefix(repo, "oci://") || strings.HasPrefix(repo, "file://") {
			continue
		}
		out = append(out, dependents.Dependency{Name: d.Name, Range: d.Version})
	}
	return out
}

// declared is the part of a version's facts its runtime and its dependencies are read from.
type declared struct {
	KubeVersion  string       `json:"kubeVersion"`
	Dependencies []Dependency `json:"dependencies"`
}

// declaredOf reads a version's facts; facts that do not parse declare nothing.
func declaredOf(raw []byte) declared {
	var d declared
	_ = json.Unmarshal(raw, &d) // facts that do not parse declare nothing
	return d
}

// attributesOf reads the attributes of versions, for the task describe.
func attributesOf(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64]declared, error) {
	rs, err := qs.HelmVersionAttributes(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]declared, len(rs))
	for _, r := range rs {
		out[r.ID] = declaredOf([]byte(r.Attributes))
	}
	return out, nil
}

// RuntimeSource reads the runtimes of chart versions from their stored attributes, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	ds, err := attributesOf(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(ds))
	for id, d := range ds {
		out[id] = Runtimes(d.KubeVersion)
	}
	return out, nil
}

// DependencySource reads the dependencies of chart versions from their stored attributes, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	ds, err := attributesOf(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(ds))
	for id, d := range ds {
		out[id] = Dependencies(d.Dependencies)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the runtime and the dependencies of a version, written by their extractors in the
// transaction of the upload that created the version.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, chart []byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	d := declaredOf(chart)
	if err := runtimes.Put(ctx, qs, versionID, Runtimes(d.KubeVersion)); err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(d.Dependencies))
}

// ViewVersions implements the port.
func (s *Store) ViewVersions(ctx context.Context, versionIDs []int64) (map[int64]rows.ViewVersion, error) {
	out := make(map[int64]rows.ViewVersion, len(versionIDs))
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		rs, err := qs.HelmViewVersions(ctx, versionIDs)
		for _, r := range rs {
			v := rows.ViewVersion{VersionID: r.ID, Chart: []byte(r.Chart), Size: r.Size, Deprecated: r.Deprecated}
			if len(r.Sha256) == 32 && r.Path != "" {
				v.Path, v.SHA256 = r.Path, digest(r.Sha256)
			}
			out[r.ID] = v
		}
		return err
	})
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error) {
	if (text == "") == (keyword == "") {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "helm: a view search sets exactly one of text and keyword")
	}
	if text != "" {
		text = textfold.Pattern(text)
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.HelmViewFind(ctx, q.HelmViewFindParams{Repos: repos, Text: text, Keyword: keyword, MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

// ViewDeprecated implements the port.
func (s *Store) ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error) {
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.HelmViewDeprecated(ctx, q.HelmViewDeprecatedParams{Repos: repos, MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

// SetDeprecation implements the port: `deprecated` of what the index writes of a live version (Q-HELM-32) and package.metadata_changed
// with the change deprecate or undeprecate and the version as written. A row that says it already is not written and records nothing.
func (s *Store) SetDeprecation(ctx context.Context, tx meta.Tx, c rows.DeprecationChange) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.HelmSetDeprecation(ctx, q.HelmSetDeprecationParams{Deprecated: c.Deprecated, RepoID: c.RepoID, Name: c.Name, Version: c.Version})
	if err != nil || n == 0 || s.o.Recorder == nil {
		return n > 0, err
	}
	change := audit.ChangeUndeprecate
	if c.Deprecated {
		change = audit.ChangeDeprecate
	}
	raw, err := json.Marshal(map[string]any{"package": c.Name, "version": c.Display, "change": change})
	if err != nil {
		return false, err
	}
	return true, s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackageMetadataChanged, c.RepoKey, c.Name, c.Actor, raw))
}

// OpenArchive implements the port; a replica without the blob store reads none.
func (s *Store) OpenArchive(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, nil
	}
	body, err := s.o.Blobs.Open(ctx, sha256, size)
	if err != nil {
		return nil, false, err
	}
	return body, true, nil
}

func rowLimit(limit int) int32 { return int32(min(max(limit, 0), math.MaxInt32)) } //nolint:gosec // bounded above
