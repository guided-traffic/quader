package marks

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The one replay handler of package.metadata_changed. An entry is a claim about the restored database: it acts only on a local repository
// of the format it names, on a package the repository holds, and there on a live version that has a live file with a digest of the entry,
// or, for an act on a package, on one with a live version. It adds no byte, takes no number and brings nothing back from the trash can. The entries come in
// the order of the acts, so each mark ends as the last act on it left it, and an entry older than an act the database holds is left.

func init() {
	journal.Register(journal.Handler{Domain: "marks", Events: []string{audit.EventPackageMetadataChanged}, Apply: replay})
}

// replay applies one entry. A repeat of what the target is already changes nothing.
func replay(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, apply, why := decode(o.Entry)
	if why != "" {
		res.Outcome = journal.Skipped
		res.Detail, _ = json.Marshal(map[string]string{"reason": why})
		return res, nil
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return res, errors.New("marks: the transaction is not one of internal/meta/postgres")
	}
	qs := q.New(ptx)
	subject := e.Package
	if e.Version != "" {
		subject += " " + e.Version
	}
	res.Subject, res.Outcome = subject, journal.SubjectUnknown
	repos, err := qs.MarksRepository(ctx, q.MarksRepositoryParams{RepoID: e.Repository, Format: e.Format})
	if err != nil || len(repos) == 0 {
		return res, err
	}
	res.Subject = repos[0].Ref + " " + subject
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // the target is as the acts after this one left it (Q-ARCH-1524)
		return res, err
	}
	pkgs, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: e.Repository, Name: e.Package})
	if err != nil || len(pkgs) == 0 {
		return res, err
	}
	t, found, err := find(ctx, qs, pkgs[0].ID, e)
	if err != nil || !found {
		return res, err
	}
	if t.Entry.Files, found, err = undecided(ctx, qs, repos[0].Ref, o, t); err != nil || !found {
		res.Outcome = journal.AlreadyInEffect
		return res, err
	}
	t.Tx, t.Q = tx, qs
	if res.Outcome, err = apply(ctx, t); err != nil || res.Outcome != journal.Applied {
		return res, err
	}
	if _, err := qs.BumpPackageRevision(ctx, pkgs[0].ID); err != nil {
		return res, err
	}
	res.Detail, err = json.Marshal(map[string]string{e.Change: subject})
	return res, err
}

// find reads what the entry is about, under the package's lock: the live version with the files of the entry it has live, or, for an act
// on a package, whether a version of it is live.
func find(ctx context.Context, qs *q.Queries, packageID int64, e Entry) (Target, bool, error) {
	t := Target{Entry: e}
	if e.Version == "" {
		live, err := qs.MarksHasVersion(ctx, packageID)
		return t, live, err
	}
	vs, err := qs.MarksVersion(ctx, q.MarksVersionParams{PackageID: packageID, Version: e.Version})
	if err != nil || len(vs) == 0 {
		return t, false, err
	}
	t.VersionID, t.Attributes, t.display = vs[0].ID, vs[0].Attributes, vs[0].DisplayVersion
	sums := make([][]byte, len(e.Files))
	for i, f := range e.Files {
		if sums[i], err = hex.DecodeString(f.SHA256); err != nil {
			return t, false, err
		}
	}
	have, err := qs.MarksHeldDigests(ctx, q.MarksHeldDigestsParams{VersionID: t.VersionID, Digests: sums})
	if err != nil {
		return t, false, err
	}
	live := make(map[string]bool, len(have))
	for _, s := range have {
		live[hex.EncodeToString(s)] = true
	}
	t.Entry.Files = slices.DeleteFunc(slices.Clone(e.Files), func(f File) bool { return !live[f.SHA256] })
	return t, len(t.Entry.Files) > 0, nil
}

// undecided are the files of the target whose mark no later act the database holds has decided, and whether the entry is still to be
// applied: a replay runs while the installation may serve, and it can run again, so an act of after the restore can be there already. It is
// asked under the package's lock, which every act takes. An act on one platform decides that file alone.
func undecided(ctx context.Context, qs *q.Queries, repository string, o journal.Object, t Target) ([]File, bool, error) {
	if o.At.IsZero() {
		return t.Entry.Files, true, nil
	}
	later, err := qs.MarksLaterActs(ctx, q.MarksLaterActsParams{
		Repository: repository, At: o.At.UTC().Format(time.RFC3339Nano), Package: t.Entry.Package,
		Versions: []string{t.Entry.Version, cmp.Or(t.display, t.Entry.Version)}, Changes: t.Entry.changes(),
	})
	if err != nil || slices.Contains(later, "") {
		return nil, false, err
	}
	left := slices.DeleteFunc(slices.Clone(t.Entry.Files), func(f File) bool { return slices.Contains(later, f.Name) })
	return left, len(left) > 0 || len(t.Entry.Files) == 0, nil
}
