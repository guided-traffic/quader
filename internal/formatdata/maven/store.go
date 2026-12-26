// Package maven is the data port of the Maven format (Q-ARCH-193, formats/maven.md R-MVN-006, R-MVN-008, R-MVN-012, R-MVN-028): the
// statements on maven_files and maven_builds (internal/meta/postgres/queries/maven.sql, migrations 00256 and 00311) behind the Store interface that
// internal/formats/maven declares, and the event package.published of a deploy. The format runs no SQL; this package holds it, and the
// composition root binds one value per replica. The values that cross it are those of internal/formats/maven/rows, a leaf.
package maven

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The tables are data (R-BAK-004): a restore brings back the files' rows with their items, and with them the tombstones of removed
// files, so that a path keeps its bytes across a restore (Q-MVN-6).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("maven_files", tables.Data, tables.Options{})
	tables.Register("maven_builds", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction of a deploy; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "maven: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("maven: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// run runs fn in tx when there is one and in a short transaction of its own otherwise.
func (s *Store) run(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	in := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	}
	if tx != nil {
		return in(tx)
	}
	return s.o.DB.InTx(ctx, in)
}

// File implements the port.
func (s *Store) File(ctx context.Context, tx meta.Tx, repoID int64, path string) (rows.File, bool, error) {
	var out rows.File
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.File{}, false
		rs, err := qs.MavenFile(ctx, q.MavenFileParams{RepoID: repoID, Path: path})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.File{
			RepoID: repoID, Path: path, GroupID: r.GroupID, ArtifactID: r.ArtifactID, Version: r.Version,
			BuildNumber: int(r.BuildNumber), Classifier: r.Classifier, Extension: r.Extension, SHA256: digest(r.Sha256),
			Archetype: r.Archetype, StoredAt: r.StoredAt.UTC(), Removed: r.RemovedAt != nil,
		}
		if r.BuildTime != nil {
			out.BuildTime = r.BuildTime.UTC()
		}
		found = true
		return nil
	})
	return out, found, err
}

// PutFile implements the port.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, f rows.File) error {
	p := q.MavenPutFileParams{
		RepoID: f.RepoID, Path: f.Path, GroupID: f.GroupID, ArtifactID: f.ArtifactID, Version: f.Version,
		BuildNumber: int32(f.BuildNumber), BuildTime: timestamp(f.BuildTime), Classifier: f.Classifier, Extension: f.Extension, //nolint:gosec // G115: a build number has at most nine digits (R-MVN-003)
		Sha256: f.SHA256[:], Archetype: f.Archetype,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.MavenPutFile(ctx, p) })
}

// PutBuild implements the port.
func (s *Store) PutBuild(ctx context.Context, tx meta.Tx, b rows.Build) error {
	p := q.MavenPutBuildParams{
		RepoID: b.RepoID, GroupID: b.GroupID, ArtifactID: b.ArtifactID, Version: b.Version,
		Number: int32(b.Number), BuiltAt: b.Time.UTC(), Uploader: b.Uploader, Stamped: b.Stamped, //nolint:gosec // G115: a build number has at most nine digits (R-MVN-003)
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.MavenPutBuild(ctx, p) })
}

// NewestBuild implements the port.
func (s *Store) NewestBuild(ctx context.Context, tx meta.Tx, repoID int64, groupID, artifactID, version string) (rows.Build, bool, error) {
	return s.newestBuild(ctx, tx, q.MavenNewestBuildParams{RepoID: repoID, GroupID: groupID, ArtifactID: artifactID, Version: version})
}

// NewestStampedBuild implements the port.
func (s *Store) NewestStampedBuild(ctx context.Context, tx meta.Tx, repoID int64, groupID, artifactID, version, uploader string) (rows.Build, bool, error) {
	return s.newestBuild(ctx, tx, q.MavenNewestBuildParams{
		RepoID: repoID, GroupID: groupID, ArtifactID: artifactID, Version: version, StampedOnly: true, Uploader: uploader,
	})
}

func (s *Store) newestBuild(ctx context.Context, tx meta.Tx, p q.MavenNewestBuildParams) (rows.Build, bool, error) {
	var out rows.Build
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Build{}, false
		rs, err := qs.MavenNewestBuild(ctx, p)
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out, found = rows.Build{
			RepoID: p.RepoID, GroupID: p.GroupID, ArtifactID: p.ArtifactID, Version: p.Version, Number: int(r.Number), Time: r.BuiltAt.UTC(),
			Uploader: r.Uploader, Stamped: r.Stamped,
		}, true
		return nil
	})
	return out, found, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, groupID, artifactID string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.MavenStoredVersions(ctx, q.MavenStoredVersionsParams{
			RepoID: repoID, GroupID: groupID, ArtifactID: artifactID, MaxRows: int64(max(limit, 0)),
		})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of a deployed file, with the guards of a first version (audit.PublishGuards: the auto
// claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote member's
// package on the strength of manage (R-REPO-048), in the transaction of the deploy.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Package, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The package is the unit its files' events name, so that the audit log shows a version's files as one row (R-OPS-056).
		Format: "maven", Unit: in.Package, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Package, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err = json.Marshal(map[string]any{"package": in.Package, "exposure": exposure})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Package, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, pkg, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + pkg},
		Repository: repoKey, Path: pkg, Details: details,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	ev.Actor = s.actorOf(ctx, actorID)
	return ev
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "system", Name: "maven"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

func digest(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}

// LiveFiles implements the port.
func (s *Store) LiveFiles(ctx context.Context, tx meta.Tx, repoID int64, groupID, artifactID, version string) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.MavenLiveFiles(ctx, q.MavenLiveFilesParams{RepoID: repoID, GroupID: groupID, ArtifactID: artifactID, Version: version})
		if err != nil {
			return err
		}
		out = make([]rows.File, len(rs))
		for i, r := range rs {
			out[i] = rows.File{
				RepoID: repoID, Path: r.Path, GroupID: groupID, ArtifactID: artifactID, Version: r.Version, BuildNumber: int(r.BuildNumber),
				Classifier: r.Classifier, Extension: r.Extension, SHA256: digest(r.Sha256), StoredAt: r.StoredAt.UTC(),
			}
			if r.BuildTime != nil {
				out[i].BuildTime = r.BuildTime.UTC()
			}
		}
		return nil
	})
	return out, err
}

// GroupJARs implements the port.
func (s *Store) GroupJARs(ctx context.Context, repoID int64, groupID string) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.MavenGroupJARs(ctx, q.MavenGroupJARsParams{RepoID: repoID, GroupID: groupID})
		if err != nil {
			return err
		}
		out = make([]rows.File, len(rs))
		for i, r := range rs {
			out[i] = rows.File{
				RepoID: repoID, Path: r.Path, GroupID: groupID, ArtifactID: r.ArtifactID, Version: r.Version, Extension: "jar",
				StoredAt: r.StoredAt.UTC(),
			}
		}
		return nil
	})
	return out, err
}

// GroupPluginFacts implements the port.
func (s *Store) GroupPluginFacts(ctx context.Context, repoID int64, groupID string, versions map[string]string) (map[string][]byte, error) {
	if len(versions) == 0 {
		return nil, nil
	}
	arg := q.MavenGroupPluginFactsParams{RepoID: repoID, GroupID: groupID}
	for a, v := range versions {
		arg.ArtifactIds, arg.Versions = append(arg.ArtifactIds, a), append(arg.Versions, v)
	}
	var out map[string][]byte
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.MavenGroupPluginFacts(ctx, arg)
		if err != nil {
			return err
		}
		out = make(map[string][]byte, len(rs))
		for _, r := range rs {
			out[r.ArtifactID] = []byte(r.Attributes)
		}
		return nil
	})
	return out, err
}

// Archetypes implements the port.
func (s *Store) Archetypes(ctx context.Context, repoID int64, after rows.ArchetypeKey, limit int) ([]rows.Archetype, error) {
	var out []rows.Archetype
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.MavenArchetypes(ctx, q.MavenArchetypesParams{
			RepoID: repoID, AfterGroup: after.GroupID, AfterArtifact: after.ArtifactID, AfterVersion: after.Version, AfterPath: after.Path,
			MaxRows: int64(limit), MaxDescription: rows.MaxArchetypeDescription,
		})
		if err != nil {
			return err
		}
		out = make([]rows.Archetype, len(rs))
		for i, r := range rs {
			out[i] = rows.Archetype{
				ArchetypeKey: rows.ArchetypeKey{GroupID: r.GroupID, ArtifactID: r.ArtifactID, Version: r.Version, Path: r.Path},
				BuildNumber:  int(r.BuildNumber), Description: r.Description,
			}
			if r.BuildTime != nil {
				out[i].BuildTime = r.BuildTime.UTC()
			}
		}
		return nil
	})
	return out, err
}

// MarkRemoved implements the port.
func (s *Store) MarkRemoved(ctx context.Context, tx meta.Tx, repoID int64, path string) (rows.File, bool, error) {
	var out rows.File
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.File{}, false
		rs, err := qs.MavenMarkRemoved(ctx, q.MavenMarkRemovedParams{RepoID: repoID, Path: path})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out, found = rows.File{
			RepoID: repoID, Path: path, GroupID: r.GroupID, ArtifactID: r.ArtifactID, Version: r.Version, BuildNumber: int(r.BuildNumber),
			Removed: true,
		}, true
		if r.BuildTime != nil {
			out.BuildTime = r.BuildTime.UTC()
		}
		return nil
	})
	return out, found, err
}

// MarkRestored implements the port.
func (s *Store) MarkRestored(ctx context.Context, tx meta.Tx, repoID int64, path string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.MavenMarkRestored(ctx, q.MavenMarkRestoredParams{RepoID: repoID, Path: path})
	})
}

// DeleteEmptyBuild implements the port.
func (s *Store) DeleteEmptyBuild(ctx context.Context, tx meta.Tx, b rows.Build) error {
	p := q.MavenDeleteEmptyBuildParams{
		RepoID: b.RepoID, GroupID: b.GroupID, ArtifactID: b.ArtifactID, Version: b.Version,
		Number: int32(b.Number), BuiltAt: b.Time.UTC(), //nolint:gosec // G115: a build number has at most nine digits (R-MVN-003)
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.MavenDeleteEmptyBuild(ctx, p) })
}

// timestamp is a build's time as a column, NULL for a release's file.
func timestamp(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}
