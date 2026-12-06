// Package quota is the storage quotas of repositories and projects (storage.md R-STOR-029, R-STOR-049; the owner's #68 of
// 2026-12-06). A repository's quota is the member storage.quota of its document, a project's a row of project_storage_quota that an
// instance administrator sets. Both bound the gross figure the column Size shows: every file in full, read as the folded counters
// plus the deltas the fold has not taken yet, so that Size, the mirror's byte bound and a quota are one number.
//
// [Service.Admit] decides one client upload before its body is read, in one statement: it refuses with 507 quota_exceeded when the
// repository or its project is at its quota, or when the declared length would cross it. A body of unknown length is refused only at
// the quota; the bodies in flight may overshoot it. Nothing is deleted at a limit, and nothing but a client's write is refused:
// deletes, downloads, property changes, cleanup, a move to another project and the product's own writes (system repositories, the
// indexes a repository generates, attestations, scan reports) never ask. What a quota does to a remote's cache fill is fill.go's.
//
// [Service.Watch] is the task quota-watch: one audit event per transition of a scope to and from its quota.
package quota

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// MinBytes is the smallest quota a repository or a project takes: 1 MiB. A smaller one is no limit anybody means.
const MinBytes int64 = 1 << 20

// Scope names the limit of a refusal, the problem member scope.
type Scope string

// The scopes of A's quotas. The installation's capacity and a full object store add theirs.
const (
	ScopeRepository Scope = "repository"
	ScopeProject    Scope = "project"
)

// Target is what an admission decides on: the repository an upload writes to (a virtual repository's deployment target, never
// the virtual one) with its own quota, and its project.
type Target struct {
	// RepoID is the repository's numeric ID.
	RepoID int64
	// Name is the repository's qualified name <project>/<key>.
	Name string
	// ProjectID is the project's UUID, ProjectKey its key.
	ProjectID  string
	ProjectKey string
	// Quota is the repository's storage.quota in bytes, 0 for none.
	Quota int64
}

// Database is what the service reads and writes; *postgres.DB implements it.
type Database interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Options configure [New].
type Options struct {
	DB    Database
	Audit audit.Recorder
	// Rejected counts a refusal by its reason ("quota"), the counter quader_storage_upload_rejections_total; nil counts none.
	Rejected func(reason string)
	Log      *slog.Logger
}

// Service is the quotas' service. A nil *Service admits everything: a host whose writes are the product's own has none.
type Service struct{ o Options }

// New creates the service.
func New(o Options) *Service {
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{o: o}
}

// Figures are what one admission read: the repository's gross size, the project's quota (0 for none) and, with one, its gross size.
type Figures struct {
	RepoUsed     int64
	ProjectQuota int64
	ProjectUsed  int64
}

// Admit decides one client upload to t before its body is read (R-STOR-029). declared is the body's length, or a negative number
// when it is unknown (a chunked body, an upload session's start). It returns the 507 of [Exceeded] or nil.
func (s *Service) Admit(ctx context.Context, t Target, declared int64) error {
	if s == nil || s.o.DB == nil {
		return nil
	}
	var f Figures
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		row, err := q.New(db).QuotaAdmission(ctx, q.QuotaAdmissionParams{RepoID: t.RepoID, ProjectID: t.ProjectID})
		f = Figures{RepoUsed: row.RepoUsed, ProjectQuota: row.ProjectQuota, ProjectUsed: row.ProjectUsed}
		return err
	})
	if err != nil {
		return err
	}
	if err := Decide(t, f, declared); err != nil {
		if s.o.Rejected != nil {
			s.o.Rejected("quota")
		}
		return err
	}
	return nil
}

// Decide is the arithmetic of an admission: the repository's quota first, then the project's. A quota is reached when what is held is
// at or above it, and crossed when a declared length would take it above.
func Decide(t Target, f Figures, declared int64) error {
	if t.Quota > 0 && over(f.RepoUsed, t.Quota, declared) {
		return Exceeded(ScopeRepository, t.Name, t.Quota, f.RepoUsed, declared)
	}
	if f.ProjectQuota > 0 && over(f.ProjectUsed, f.ProjectQuota, declared) {
		return Exceeded(ScopeProject, t.ProjectKey, f.ProjectQuota, f.ProjectUsed, declared)
	}
	return nil
}

func over(used, limit, declared int64) bool {
	if used >= limit {
		return true
	}
	return declared > 0 && declared > limit-used
}

// Exceeded is the refusal of R-STOR-029: 507 quota_exceeded with no Retry-After (nothing predicts when space is freed) and the
// members quota (the repository's qualified name or the project's key), scope, limitBytes and usedBytes, and a detail that names the
// limit, the figures and who can change them. Every format renders it in its own shape; OCI as 413 SIZE_INVALID with this detail.
func Exceeded(scope Scope, name string, limit, used, declared int64) error {
	var who, what string
	switch scope {
	case ScopeProject:
		what = "project " + name
		who = "An instance administrator can raise the project's quota; deleting content or running the repositories' cleanup rules frees space."
	default:
		what = "repository " + name
		who = "The project's Owner can raise the repository's quota; deleting content or running its cleanup rules frees space."
	}
	held := fmt.Sprintf("holds %s of its quota of %s", Bytes(used), Bytes(limit))
	if used < limit && declared > 0 {
		held = fmt.Sprintf("holds %s of its quota of %s, and the upload of %s would cross it", Bytes(used), Bytes(limit), Bytes(declared))
	}
	return errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded,
		fmt.Sprintf("The storage quota of the %s is reached: it %s. %s", what, held, who),
		errs.WithExtension("quota", name), errs.WithExtension("scope", string(scope)),
		errs.WithExtension("limitBytes", limit), errs.WithExtension("usedBytes", used))
}

// Bytes renders a size for a sentence, in binary units with one decimal (1.5 GiB); below 1 KiB in bytes.
func Bytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d bytes", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
