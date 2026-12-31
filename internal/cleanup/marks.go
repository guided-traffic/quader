package cleanup

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// MarkCursor is the position of a page of marks or exceptions: the last one's time and id.
type MarkCursor struct {
	At time.Time
	ID string
}

// Marks reads a page of a rule's marks, oldest first; repoID narrows an instance-wide rule's marks to one repository (0: all).
func (s *Service) Marks(ctx context.Context, ruleID string, repoID int64, after MarkCursor, limit int) ([]Mark, error) {
	var out []Mark
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		p := q.CleanupMarksPageParams{RuleID: ruleID, RepoID: repoID, MaxRows: int32(min(limit, 10000))} //nolint:gosec // bounded
		if after.ID != "" {
			p.AfterUs, p.AfterID = after.At.UnixMicro(), after.ID
		}
		rows, err := qs.CleanupMarksPage(ctx, p)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, Mark{
				ID: r.ID, RepoID: r.RepoID, VersionID: r.VersionID, ItemID: r.ItemID, Package: r.Package, Version: r.Version,
				RevisedAt: fromMicros(r.RevisedUs), MarkedAt: time.UnixMicro(r.MarkedUs).UTC(), ExecuteAt: fromMicros(r.ExecuteUs),
			})
		}
		return nil
	})
	return out, err
}

// MarkCount is the number of a rule's marks; repoID narrows an instance-wide rule's to one repository (0: all).
func (s *Service) MarkCount(ctx context.Context, ruleID string, repoID int64) (int64, error) {
	var n int64
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) (err error) {
		n, err = qs.CleanupMarkCount(ctx, q.CleanupMarkCountParams{RuleID: ruleID, RepoID: repoID})
		return err
	})
	return n, err
}

// MarkTarget is a mark with what a decision on it needs: its rule and what it marks; a remote OCI repository's cached tag has the
// negative id of its cache entry as its VersionID, as the listing names it.
type MarkTarget struct {
	ID         string
	RuleID     string
	RuleKey    string
	RuleRepoID int64
	Repo       repository.Repository
	VersionID  int64
	ItemID     int64
	Package    string
	Version    string
	Path       string
}

// Mark reads a mark with its rule and what it marks; found is false for none (or a repository that is gone).
func (s *Service) Mark(ctx context.Context, id string) (MarkTarget, bool, error) {
	var rows []q.CleanupMarkGetRow
	if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) (err error) {
		rows, err = qs.CleanupMarkGet(ctx, id)
		return err
	}); err != nil || len(rows) == 0 {
		return MarkTarget{}, false, err
	}
	r := rows[0]
	repo, err := s.o.Repos.ByID(ctx, r.RepoID)
	if err != nil {
		return MarkTarget{}, false, nil //nolint:nilerr // a repository that is gone takes its marks with it
	}
	return MarkTarget{
		ID: r.ID, RuleID: r.RuleID, RuleKey: r.RuleKey, RuleRepoID: r.RuleRepoID, Repo: repo, VersionID: r.VersionID,
		ItemID: r.ItemID, Package: r.Package, Version: r.Version, Path: r.Path,
	}, true, nil
}

// Keep removes a mark and records the exception of its version (or file) for its rule: the rule never marks or deletes it again until
// the exception is removed. The caller decided `delete` on the version.
func (s *Service) Keep(ctx context.Context, m MarkTarget, c Caller) (string, error) {
	id := uuid.Must(uuid.NewV7()).String()
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		n, err := qs.CleanupMarkDelete(ctx, m.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return notFound("The mark")
		}
		// A remote OCI repository's cached tag is its cache entry, named by the entry's negative id (Q-OCI-342).
		p := q.CleanupExceptionInsertParams{
			ID: id, RuleID: m.RuleID, RepoID: m.Repo.NumericID(), VersionID: m.VersionID, ItemID: m.ItemID, NowUs: s.o.Now().UnixMicro(),
			Actor: c.PrincipalID,
		}
		if m.VersionID < 0 {
			p.VersionID, p.EntryID = 0, -m.VersionID
		}
		if _, err := qs.CleanupExceptionInsert(ctx, p); err != nil {
			return err
		}
		return s.event(ctx, tx, c, audit.EventCleanupVersionKept, Rule{ID: m.RuleID, Key: m.RuleKey, RepoID: m.RuleRepoID},
			map[string]any{"package": m.Package, "version": m.Version, "path": m.Path, "mark": m.ID, "exception": id})
	})
	return id, err
}

// Exceptions reads a page of a rule's exceptions, newest first.
func (s *Service) Exceptions(ctx context.Context, ruleID string, after MarkCursor, limit int) ([]Exception, error) {
	var out []Exception
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		p := q.CleanupExceptionsPageParams{RuleID: ruleID, MaxRows: int32(min(limit, 10000))} //nolint:gosec // bounded
		if after.ID != "" {
			p.AfterUs, p.AfterID = after.At.UnixMicro(), after.ID
		}
		rows, err := qs.CleanupExceptionsPage(ctx, p)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, Exception{
				ID: r.ID, RepoID: r.RepoID, VersionID: r.VersionID, ItemID: r.ItemID, Package: r.Package,
				Version: r.Version, RevisedAt: fromMicros(r.RevisedUs), CreatedAt: time.UnixMicro(r.CreatedUs).UTC(), CreatedBy: r.CreatedBy,
			})
		}
		return nil
	})
	return out, err
}

// DeleteException removes an exception of a rule: the rule may mark and delete the version again.
func (s *Service) DeleteException(ctx context.Context, r Rule, id string, c Caller) error {
	return s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		n, err := qs.CleanupExceptionDelete(ctx, q.CleanupExceptionDeleteParams{ID: id, RuleID: r.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return notFound("The exception")
		}
		return s.event(ctx, tx, c, audit.EventCleanupExceptionRemoved, r, map[string]any{"exception": id})
	})
}

// MarksOfVersions reads the marks of versions, for their reads (the badge "deletion scheduled"); a version without one is absent. Each
// version's marks come in the order of their time: the earliest deletion first, one the button executes last.
func (s *Service) MarksOfVersions(ctx context.Context, ids []int64) (map[int64][]UnitMark, error) {
	out := map[int64][]UnitMark{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []q.CleanupMarksOfVersionsRow
	if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) (err error) {
		rows, err = qs.CleanupMarksOfVersions(ctx, ids)
		return err
	}); err != nil {
		return nil, err
	}
	repos := s.markRepos()
	for _, r := range rows {
		if repo, ok := repos(ctx, r.RepoID); ok {
			out[r.VersionID] = append(out[r.VersionID], unitMark(r.ID, r.RuleKey, r.RuleRepoID, repo.Name, r.MarkedUs, r.ExecuteUs))
		}
	}
	return out, nil
}

// RevisionMark is the mark of one revision of a version.
type RevisionMark struct {
	Revision string
	Mark     UnitMark
}

// MarksOfRevisions reads the marks of the revisions of versions of a format, for a version's read (the badge of its tab Revisions,
// Q-CONAN-10510): of each marked revision its earliest, by version, then by revision. A format whose versions have no revisions has none.
func (s *Service) MarksOfRevisions(ctx context.Context, format string, ids []int64) (map[int64][]RevisionMark, error) {
	out := map[int64][]RevisionMark{}
	if !hasRevisions(format) || len(ids) == 0 {
		return out, nil
	}
	var rows []q.CleanupMarksOfRevisionsRow
	if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) (err error) {
		rows, err = qs.CleanupMarksOfRevisions(ctx, ids)
		return err
	}); err != nil {
		return nil, err
	}
	repos := s.markRepos()
	for _, r := range rows {
		of := out[r.VersionID]
		if n := len(of); n > 0 && of[n-1].Revision == r.Revision {
			continue // a later mark, another rule's
		}
		if repo, ok := repos(ctx, r.RepoID); ok {
			out[r.VersionID] = append(of, RevisionMark{r.Revision, unitMark(r.ID, r.RuleKey, r.RuleRepoID, repo.Name, r.MarkedUs, r.ExecuteUs)})
		}
	}
	return out, nil
}

// MarksOfItems reads the marks that delete files, for a file's read and a folder's rows: a file's own, which a rule of a format without
// versions sets (storage.md R-STOR-039), and the mark of the version a file belongs to with that version (storage.md Q-STOR-803), kept
// only where the version's removal takes the file (Q-STOR-815); each file's in the order MarksOfVersions gives a version's. A file without
// one is absent. One statement for the files, and one for the removal of the versions marked among them.
func (s *Service) MarksOfItems(ctx context.Context, ids []int64) (map[int64][]UnitMark, error) {
	out := map[int64][]UnitMark{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []q.CleanupMarksOfItemsRow
	if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		cand, err := qs.CleanupMarksOfItems(ctx, ids)
		if err != nil {
			return err
		}
		takes, err := versionPaths(ctx, qs, markedVersions(cand))
		rows = deletedWith(cand, takes)
		return err
	}); err != nil {
		return nil, err
	}
	repos := s.markRepos()
	for _, r := range rows {
		repo, ok := repos(ctx, r.RepoID)
		if !ok {
			continue
		}
		m := unitMark(r.ID, r.RuleKey, r.RuleRepoID, repo.Name, r.MarkedUs, r.ExecuteUs)
		if r.VersionID != 0 {
			m.Version = &MarkedVersion{Format: repo.Format, Package: r.Package, DisplayName: r.DisplayName, Version: r.Version}
		}
		out[r.ItemID] = append(out[r.ItemID], m)
	}
	return out, nil
}

// markedVersions are the versions whose marks the rows name, each once.
func markedVersions(rows []q.CleanupMarksOfItemsRow) []int64 {
	var out []int64
	seen := map[int64]bool{}
	for _, r := range rows {
		if r.VersionID != 0 && !seen[r.VersionID] {
			seen[r.VersionID] = true
			out = append(out, r.VersionID)
		}
	}
	return out
}

// deletedWith keeps the marks that delete their file: a file's own (the execution removes the file itself) and a version's on a file the
// version's removal takes (takes, versionPaths). An item linked to a version that its removal leaves, such as content another version
// shares, carries no badge of that version (Q-STOR-815).
func deletedWith(rows []q.CleanupMarksOfItemsRow, takes map[int64][]string) []q.CleanupMarksOfItemsRow {
	out := rows[:0:0]
	for _, r := range rows {
		if r.VersionID == 0 || slices.Contains(takes[r.VersionID], r.Path) {
			out = append(out, r)
		}
	}
	return out
}

// markRepos names the repositories of a read's marks from the replica's snapshot, each once; a repository that is gone takes its marks
// with it, so its mark is left out.
func (s *Service) markRepos() func(context.Context, int64) (repository.Repository, bool) {
	seen := map[int64]repository.Repository{}
	return func(ctx context.Context, id int64) (repository.Repository, bool) {
		if repo, ok := seen[id]; ok {
			return repo, true
		}
		repo, err := s.o.Repos.ByID(ctx, id)
		if err != nil {
			return repository.Repository{}, false
		}
		seen[id] = repo
		return repo, true
	}
}

// unitMark is a mark's row as its reads show it: an instance-wide rule has no repository.
func unitMark(id, ruleKey string, ruleRepoID int64, repo qname.Repo, markedUs, executeUs int64) UnitMark {
	sc := ScopeRepository
	if ruleRepoID == 0 {
		sc = ScopeInstance
	}
	return UnitMark{
		MarkID: id, RuleKey: ruleKey, Scope: sc, Repo: repo, MarkedAt: time.UnixMicro(markedUs).UTC(), ExecuteAt: fromMicros(executeUs),
	}
}

// selects reports whether an instance-wide rule reaches a repository: one of its formats, eligible, named by an include selector and by
// no exclude selector.
func selects(s Spec, repo repository.Repository) bool {
	if Eligible(repo) != nil || repo.Lifecycle == repository.Deleting || s.Repositories == nil {
		return false
	}
	found := false
	for _, f := range s.Formats {
		if f == repo.Format {
			found = true
		}
	}
	if !found {
		return false
	}
	match := func(list []string) bool {
		for _, t := range list {
			sel, err := qname.ParseSelector(t, qname.Context{})
			if err == nil && selectorMatches(sel, repo) {
				return true
			}
		}
		return false
	}
	return match(s.Repositories.Include) && !match(s.Repositories.Exclude)
}

// selectorMatches decides a selector of an instance context on a repository (R-AUTHZ-004).
func selectorMatches(sel qname.Selector, repo repository.Repository) bool {
	if sel.Format != "" && sel.Format != repo.Format {
		return false
	}
	switch sel.Kind {
	case qname.SelectorKey:
		return sel.Project == repo.Name.Project && sel.Key == repo.Name.Key
	case qname.SelectorPattern:
		return qname.Glob(sel.ProjectGlob, repo.Name.Project) && qname.Glob(sel.KeyGlob, repo.Name.Key)
	case qname.SelectorClass:
		return sel.Class == "any" || sel.Class == string(repo.Class)
	}
	return false
}
