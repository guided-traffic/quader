package maven

import (
	"context"
	"encoding/json"
	"math"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// What the Maven format reads of a stored version beyond its files (formats/maven.md R-MVN-021, R-MVN-023): the Java and the
// dependencies its facts declare, and the statements of the package screens over the version's attributes and its files
// (queries/maven_view.sql). The facts are rows.Facts: the POM's, with the Java line and the plugin prefix of the main JAR.

// Runtimes reads the runtime a version declares (R-VULN-038, R-MVN-023): Java, by the line its main JAR's classes need ("8", "21") as the
// end-of-life data's eclipse-temurin names its lines (Q-MVN-20). A version whose main JAR named no class declares none.
func Runtimes(java string) []runtimes.Need {
	if java == "" {
		return nil
	}
	return []runtimes.Need{{Product: runtimeeol.ProductJava, Declared: java}}
}

// The scope of a dependency that names none, Maven's default.
const scopeCompile = "compile"

// Dependencies reads the artifacts a version depends on (R-API-086, R-MVN-023): one row per dependency of the POM, the package
// `groupId:artifactId` as written, the kind its scope (`compile` for none, as Maven reads it), the range its version as written, "" for a
// version its parent's dependencyManagement names. A dependency without a group or an artifact names no package.
func Dependencies(deps []rows.Dependency) []dependents.Dependency {
	var out []dependents.Dependency
	for _, d := range deps {
		if d.GroupID == "" || d.ArtifactID == "" {
			continue
		}
		scope := d.Scope
		if scope == "" {
			scope = scopeCompile
		}
		out = append(out, dependents.Dependency{Name: d.GroupID + ":" + d.ArtifactID, Kind: scope, Range: d.Version})
	}
	return out
}

// factsOf reads a version's facts; facts that do not parse declare nothing.
func factsOf(raw []byte) rows.Facts {
	var fx rows.Facts
	_ = json.Unmarshal(raw, &fx) // facts that do not parse declare nothing
	return fx
}

// attributesOf reads the facts of versions, for the task describe.
func attributesOf(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64]rows.Facts, error) {
	rs, err := qs.MavenVersionAttributes(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]rows.Facts, len(rs))
	for _, r := range rs {
		out[r.ID] = factsOf([]byte(r.Attributes))
	}
	return out, nil
}

// RuntimeSource reads the runtimes of versions from their stored attributes, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	fs, err := attributesOf(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(fs))
	for id, fx := range fs {
		out[id] = Runtimes(fx.Java)
	}
	return out, nil
}

// DependencySource reads the dependencies of versions from their stored attributes, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	fs, err := attributesOf(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(fs))
	for id, fx := range fs {
		out[id] = Dependencies(fx.Dependencies)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the runtime and the dependencies of a version, written by their extractors in the
// transaction of the deploy or the fill that changed its facts.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, facts []byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	fx := factsOf(facts)
	if err := runtimes.Put(ctx, qs, versionID, Runtimes(fx.Java)); err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(fx.Dependencies))
}

// ViewVersions implements the port: the attributes of the versions in one statement, and their files in a second.
func (s *Store) ViewVersions(ctx context.Context, vs []rows.VersionRef, files bool) (map[int64]rows.ViewVersion, error) {
	out := make(map[int64]rows.ViewVersion, len(vs))
	ids := make([]int64, len(vs))
	p := q.MavenViewFilesParams{
		Ids: ids, GroupIds: make([]string, len(vs)), ArtifactIds: make([]string, len(vs)), Versions: make([]string, len(vs)),
	}
	for i, v := range vs {
		ids[i], p.GroupIds[i], p.ArtifactIds[i], p.Versions[i] = v.ID, v.GroupID, v.ArtifactID, v.Version
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		as, err := qs.MavenVersionAttributes(ctx, ids)
		if err != nil {
			return err
		}
		for _, a := range as {
			out[a.ID] = rows.ViewVersion{Attributes: []byte(a.Attributes)}
		}
		if !files {
			return nil
		}
		fs, err := qs.MavenViewFiles(ctx, p)
		if err != nil {
			return err
		}
		for _, f := range fs {
			v := out[f.ID]
			vf := rows.ViewFile{
				Path: f.Path, Classifier: f.Classifier, Extension: f.Extension, BuildNumber: int(f.BuildNumber), Size: f.Size,
			}
			if f.BuildTime != nil {
				vf.BuildTime = f.BuildTime.UTC()
			}
			v.Files = append(v.Files, vf)
			out[f.ID] = v
		}
		return earlierBuilds(ctx, qs, p, out)
	})
	return out, err
}

// earlierBuilds adds to each snapshot version its live builds below the newest, newest first, at most rows.MaxEarlierBuilds, and their
// count (R-MVN-009).
func earlierBuilds(ctx context.Context, qs *q.Queries, p q.MavenViewFilesParams, out map[int64]rows.ViewVersion) error {
	bs, err := qs.MavenViewBuilds(ctx, q.MavenViewBuildsParams{
		Ids: p.Ids, GroupIds: p.GroupIds, ArtifactIds: p.ArtifactIds, Versions: p.Versions, MaxRows: rows.MaxEarlierBuilds,
	})
	if err != nil {
		return err
	}
	for _, b := range bs {
		v, ok := out[b.ID]
		if !ok || b.BuildTime == nil {
			continue
		}
		v.EarlierBuilds = append(v.EarlierBuilds, rows.ViewBuild{
			Number: int(b.BuildNumber), Time: b.BuildTime.UTC(), StoredAt: time.UnixMicro(b.StoredUs).UTC(), Uploader: b.Uploader, Size: b.Size,
		})
		v.EarlierBuildCount = int(b.Earlier)
		out[b.ID] = v
	}
	return nil
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error) {
	if text == "" {
		return nil, nil
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.MavenViewFind(ctx, q.MavenViewFindParams{Repos: repos, Text: textfold.Pattern(text), MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

func rowLimit(limit int) int32 { return int32(min(max(limit, 0), math.MaxInt32)) } //nolint:gosec // bounded above
