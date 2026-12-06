package quota

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ProjectQuota is a project's quota and the figure it is measured against (GET /api/v1/projects/{projectKey}/storage-quota).
type ProjectQuota struct {
	// Bytes is the quota, 0 for none; Version its ETag, 0 for none.
	Bytes     int64
	Version   int64
	UpdatedAt time.Time
	UpdatedBy string // the principal's UUID, empty when unknown
	// Used is the project's gross size (R-STOR-049), every repository of it counted; Cached the part of it its remote repositories'
	// caches hold, which can take the project above its quota because a fill is never refused (fill.go).
	Used, Cached int64
}

// Reached reports whether the project holds at least its quota.
func (p ProjectQuota) Reached() bool { return p.Bytes > 0 && p.Used >= p.Bytes }

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("quota: not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// Project reads a project's quota and gross size, by the project's UUID.
func (s *Service) Project(ctx context.Context, projectID string) (ProjectQuota, error) {
	var out ProjectQuota
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.ProjectStorageQuota(ctx, projectID)
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			r := rows[0]
			out = ProjectQuota{Bytes: r.QuotaBytes, Version: r.Version, UpdatedAt: r.UpdatedAt.Time.UTC(), UpdatedBy: r.UpdatedBy}
		}
		g, err := qs.ProjectGrossBytes(ctx, projectID)
		out.Used, out.Cached = g.Used, g.Cached
		return err
	})
	return out, err
}

// SetProject sets or replaces a project's quota (R-STOR-029); version 0 creates one, any other replaces it when it matches, else
// the 412 of a stale ETag. The change is audited in its transaction as storage.quota.changed.
func (s *Service) SetProject(ctx context.Context, actor audit.Actor, projectID, projectKey string, before, bytes, version int64) error {
	if bytes < MinBytes {
		return errs.E(errs.Invalid, errs.CodeValidation, "The quota is too small.", errs.WithFields(errs.FieldError{
			Pointer: "/quotaBytes", Code: "invalid_value", Detail: "must be at least 1048576 bytes (1 MiB)",
		}))
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err := qs.UpsertProjectStorageQuota(ctx, q.UpsertProjectStorageQuotaParams{
			ProjectID: projectID, QuotaBytes: bytes, Actor: actor.ID, Version: version,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The project's storage quota", 0)
		}
		return s.changed(ctx, tx, actor, projectKey, before, bytes)
	})
}

// DeleteProject removes a project's quota when version matches, else the 412 of a stale ETag.
func (s *Service) DeleteProject(ctx context.Context, actor audit.Actor, projectID, projectKey string, before, version int64) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err := qs.DeleteProjectStorageQuota(ctx, q.DeleteProjectStorageQuotaParams{ProjectID: projectID, Version: version})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The project's storage quota", 0)
		}
		return s.changed(ctx, tx, actor, projectKey, before, 0)
	})
}

// changed records storage.quota.changed; a quota of 0 is none, written as null.
func (s *Service) changed(ctx context.Context, tx meta.Tx, actor audit.Actor, projectKey string, before, after int64) error {
	nullable := func(n int64) any {
		if n == 0 {
			return nil
		}
		return n
	}
	details, err := json.Marshal(map[string]any{"project": projectKey, "before": nullable(before), "after": nullable(after)})
	if err != nil {
		return err
	}
	return s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventStorageQuotaChanged, Outcome: audit.Success, Actor: actor, Project: projectKey, Details: details,
	})
}

// RepositoryQuota is a repository's quota and its figures, and its project's (GET …/repositories/{repoKey}/storage-quota).
type RepositoryQuota struct {
	// Bytes is the repository's own quota, 0 for none; Used its gross size; Scheduled the gross bytes its cleanup rules hold marked
	// for a scheduled deletion, which their execution would free.
	Bytes, Used, Scheduled int64
	// Project is the project's quota and gross size.
	Project ProjectQuota
}

// Repository reads a repository's figures and its project's in one read.
func (s *Service) Repository(ctx context.Context, t Target) (RepositoryQuota, error) {
	out := RepositoryQuota{Bytes: t.Quota}
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		row, err := qs.QuotaAdmission(ctx, q.QuotaAdmissionParams{RepoID: t.RepoID, ProjectID: t.ProjectID})
		if err != nil {
			return err
		}
		out.Used = row.RepoUsed
		if out.Scheduled, err = qs.RepositoryScheduledBytes(ctx, t.RepoID); err != nil {
			return err
		}
		out.Project.Bytes = row.ProjectQuota
		g, err := qs.ProjectGrossBytes(ctx, t.ProjectID)
		out.Project.Used, out.Project.Cached = g.Used, g.Cached
		return err
	})
	return out, err
}
