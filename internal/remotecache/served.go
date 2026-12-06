package remotecache

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/servedknown"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A remote's period counts from a cached file's last download (storage.md R-STOR-045). A download a Bastion served from its cache reaches
// the main installation only by its reports (R-BAS-140): while a registration that distributes the repository is overdue, or lost a
// download it served within the period, the task removes nothing in that repository and reports it as held with the reason; a later run
// cleans it once the reports go through.

// HeldRepository is a repository the run left, with the reason.
type HeldRepository struct {
	Repository string `json:"repository"`
	Reason     string `json:"reason"`
}

// heldReason is the reason the task leaves a repository whose rows of BastionServedUnknown are rows, "" for none.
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
	return "Cached files not removed: " + strings.Join(why, "; ") + ". A download through it within the period is not known here; a " +
		"later run removes them once the Bastion's reports go through."
}

// servedHold is the reason the task leaves the repository for files unused since start, "" when the downloads of the period are known.
func (c *Cleaner) servedHold(ctx context.Context, repoID int64, start time.Time) (string, error) {
	now := c.o.Now()
	var rows []q.BastionServedUnknownRow
	err := c.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("remote-cache-cleanup: the transaction is not one of internal/meta/postgres")
		}
		var err error
		rows, err = q.New(ptx).BastionServedUnknown(ctx, q.BastionServedUnknownParams{
			RepoID: repoID, OverdueBefore: now.Add(-iface.ServedOverdue).UTC().Format(time.RFC3339Nano), WindowStart: start.UTC().Format(time.RFC3339Nano),
		})
		return err
	})
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return heldReason(rows, now, start), nil
}
