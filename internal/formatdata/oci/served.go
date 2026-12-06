package oci

import (
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/servedknown"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The untagged images' window counts from the later of losing the last tag and the last pull by digest (R-OCI-018). A pull a Bastion
// served from its cache reaches the main installation only by its reports (R-BAS-140): while a registration that distributes the
// repository is overdue, or lost a download it served within the window, the pulls of the window are not known, and the phase removes
// nothing in that repository; the run reports it as held with the reason, and a later run sweeps it once the reports go through. The
// blob phase is not held: it removes what no manifest references, which no pull by digest can reach.

// HeldRepository is a repository the manifest phase left, with the reason.
type HeldRepository struct {
	Repository string `json:"repository"`
	Reason     string `json:"reason"`
}

// heldReason is the reason the manifest phase leaves a repository whose rows of BastionServedUnknown are rows, "" for none.
func heldReason(rows []q.BastionServedUnknownRow, now, start time.Time) string {
	es := make([]servedknown.Entry, len(rows))
	for i, r := range rows {
		es[i] = servedknown.Entry{Bastion: r.Bastion, Reported: time.UnixMicro(r.ReportedUs)}
		if r.LostUs != 0 {
			es[i].Lost = time.UnixMicro(r.LostUs)
		}
	}
	why := servedknown.Why(es, now, start)
	if len(why) == 0 {
		return ""
	}
	return "Untagged images not removed: " + strings.Join(why, "; ") + ". A pull by digest through it within the window is not known " +
		"here; a later run removes them once the Bastion's reports go through."
}

// servedHold is the reason the manifest phase leaves the repository for a window, "" when the pulls of the window are known.
func (s *Sweeper) servedHold(ctx context.Context, repoID int64, window time.Duration) (string, error) {
	now := s.o.Now()
	start := now.Add(-window)
	var rows []q.BastionServedUnknownRow
	err := s.o.Store.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		rows, err = qs.BastionServedUnknown(ctx, q.BastionServedUnknownParams{
			RepoID: repoID, OverdueBefore: now.Add(-iface.ServedOverdue).UTC().Format(time.RFC3339Nano), WindowStart: start.UTC().Format(time.RFC3339Nano),
		})
		return err
	})
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return heldReason(rows, now, start), nil
}
