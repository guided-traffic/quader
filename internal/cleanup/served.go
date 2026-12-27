package cleanup

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// A Bastion's cache hits count as downloads at the main installation (bastion.md R-BAS-140): every replica reports them about every
// minute, and the intake moves the items' last download by them. Until a report arrived, what a Bastion served is not known here, so
// "not downloaded for N days" judges no repository a registration distributes while that registration's last report is overdue
// (iface.ServedOverdue) or it lost a download it served within the rule's N days: the run notes the repository as skipped with the
// reason and removes and marks nothing in it, and a later run judges it once the reports go through. The other conditions do not read
// downloads and are not held back.

// servedUnknown is the reason a repository's downloads are unknown to the rule's "not downloaded for N days", "" when they are known or
// the rule has no such condition.
func (x *executor) servedUnknown(ctx context.Context, repo repository.Repository) (string, error) {
	days := x.ev.cond.NotDownloadedForDays
	if days <= 0 {
		return "", nil
	}
	now, start := x.ev.now, x.ev.days(days)
	var rows []q.BastionServedUnknownRow
	err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		var err error
		rows, err = qs.BastionServedUnknown(ctx, q.BastionServedUnknownParams{
			RepoID: repo.NumericID(), OverdueBefore: now.Add(-iface.ServedOverdue).UTC().Format(time.RFC3339Nano),
			WindowStart: start.UTC().Format(time.RFC3339Nano),
		})
		return err
	})
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return servedReason(rows, now, start), nil
}

// servedReason says per registration why the repository's downloads are not known: its overdue report, or the download it lost.
func servedReason(rows []q.BastionServedUnknownRow, now, start time.Time) string {
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		at := time.UnixMicro(r.ReportedUs).UTC()
		switch {
		case now.Sub(at) > iface.ServedOverdue:
			parts = append(parts, fmt.Sprintf("the Bastion %s distributes it and last reported the downloads it served from its cache at %s, "+
				"more than %d minutes before the run", r.Bastion, at.Format(time.RFC3339), int(iface.ServedOverdue.Minutes())))
		case r.LostUs != 0 && !time.UnixMicro(r.LostUs).Before(start):
			parts = append(parts, fmt.Sprintf("the Bastion %s distributes it and lost its count of downloads served from its cache at %s, within "+
				"the rule's days", r.Bastion, time.UnixMicro(r.LostUs).UTC().Format(time.RFC3339)))
		}
	}
	return "Not judged: " + strings.Join(parts, "; ") + ". \"Not downloaded for N days\" cannot tell what was downloaded through it, " +
		"so nothing here is removed or marked by this run; a later run judges it once the Bastion's reports go through."
}

// skipServed notes a repository whose downloads are unknown as skipped and reports whether it did; the run then leaves it.
func (x *executor) skipServed(ctx context.Context, repo repository.Repository) bool {
	reason, err := x.servedUnknown(ctx, repo)
	if err != nil {
		x.fail(err)
		return true
	}
	if reason == "" {
		return false
	}
	x.skip(ctx, repo, reason)
	return true
}

// skip notes a repository the run does not judge as an item with the reason (ItemSkipped).
func (x *executor) skip(ctx context.Context, repo repository.Repository, reason string) {
	row := itemRow{RepoID: repo.NumericID(), Repository: repo.Name.String(), Status: ItemSkipped, Message: reason}
	if x.draft != nil {
		// An unsaved rule's preview names the skipped repository among its items, written nowhere (Q-STOR-554).
		x.draft.add([]itemRow{row})
		return
	}
	if err := x.s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		return insertItems(ctx, qs, x.run.ID, []itemRow{row})
	}); err != nil {
		x.fail(err)
	}
	x.s.o.Log.Info("cleanup: a repository was not judged", "run", x.run.ID, "repository", repo.Name.String(), "reason", reason)
}
