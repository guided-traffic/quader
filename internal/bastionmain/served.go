package bastionmain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The downloads a Bastion served from its cache move the download statistics of the main installation's items (R-BAS-140, Q-BAS-561,
// closing H-2576): every replica reports its count per repository and content about every minute (iface.ServedEvery), whatever
// audit.record_downloads says, and the intake adds it to item_download_stats of the items that hold the content, in one transaction
// with the report's ID and the registration's time of report.

// servedRow is a row of BastionServedStamp: the main installation's time of the last download.
type servedRow struct {
	Repository string `json:"repository"`
	SHA256     string `json:"sha256"`
	N          int64  `json:"n"`
	At         string `json:"at"`
}

// ServedOutcome says what a report of served downloads did.
type ServedOutcome struct {
	// Items are the items whose statistics moved.
	Items int64
	// Repeated is true for a report whose ID the intake took before: a resend, or a spool line delivered again. It moved nothing but the
	// registration's time of report.
	Repeated bool
}

// placeBack is the main installation's judgement of a time of the report: as long before now as it lay before the report's time of
// sending on the replica's clock, never after now (R-BAS-140). The replica's clock gives a distance, never a time.
func placeBack(s *iface.ServedReport, t, now time.Time) time.Time {
	return now.Add(-s.Before(t))
}

// servedRows are the rows of the stamp, their times placed back from now.
func servedRows(s *iface.ServedReport, now time.Time) []servedRow {
	rows := make([]servedRow, len(s.Rows))
	for i, r := range s.Rows {
		rows[i] = servedRow{Repository: r.Repository, SHA256: r.SHA256, N: r.Count, At: placeBack(s, r.Last, now).UTC().Format(time.RFC3339Nano)}
	}
	return rows
}

// validServed refuses a report that breaks its contract, 422 with the member: a replica that sent it cannot send it better.
func validServed(s *iface.ServedReport) error {
	if s == nil {
		return nil
	}
	if err := s.Validate(); err != nil {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The batch's served downloads break a rule of the interface.",
			errs.WithFields(errs.FieldError{Pointer: "/served", Code: "invalid", Detail: err.Error()}))
	}
	return nil
}

// acceptServed moves the statistics by a report and notes the registration's report (R-BAS-140), in one transaction: the report's ID
// is kept once in bastion_spooled_event until max_age after its receipt, and a report whose ID was kept before moves no statistics, so
// a resend after an answer that was lost counts nothing twice. The registration's time of report is the time of receipt, its time of
// loss the report's loss placed back from it. A batch without a report, or an intake without a database, does nothing.
func (in *Intake) acceptServed(ctx context.Context, rec Recognition, s *iface.ServedReport, now time.Time) (ServedOutcome, error) {
	w := in.o.Served
	if s == nil || w == nil {
		return ServedOutcome{}, nil
	}
	lost := ""
	if s.Lost > 0 && s.LostLast != nil {
		lost = placeBack(s, *s.LostLast, now).UTC().Format(time.RFC3339Nano)
	}
	var raw []byte
	if len(s.Rows) > 0 {
		var err error
		if raw, err = json.Marshal(servedRows(s, now)); err != nil {
			return ServedOutcome{}, err
		}
	}
	var out ServedOutcome
	err := w.InTx(ctx, func(tx meta.Tx) error {
		out = ServedOutcome{}
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		qs := q.New(ptx)
		if s.ID != "" {
			fresh, err := qs.BastionSpooledEventsInsert(ctx, q.BastionSpooledEventsInsertParams{
				Ids: []string{s.ID}, KeepUntil: []string{now.Add(in.o.MaxAge).UTC().Format(time.RFC3339Nano)},
			})
			if err != nil {
				return err
			}
			out.Repeated = len(fresh) == 0
		}
		if out.Repeated {
			lost = "" // the loss was noted with the first delivery
		} else if raw != nil {
			n, err := qs.BastionServedStamp(ctx, q.BastionServedStampParams{Rows: string(raw), BastionID: rec.BastionID})
			if err != nil {
				return err
			}
			out.Items = n
		}
		return qs.BastionServedNote(ctx, q.BastionServedNoteParams{
			BastionID: rec.BastionID, ReportedAt: now.UTC().Format(time.RFC3339Nano), LostAt: lost,
		})
	})
	if err != nil {
		return ServedOutcome{}, err
	}
	return out, nil
}
