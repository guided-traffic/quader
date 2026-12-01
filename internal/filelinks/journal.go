package filelinks

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Replay of file.link.revoked (R-HA-054, R-STOR-112): a restore revokes again the links the journal names that the restored database
// holds alive, so a link revoked after the restore point, or whose file was deleted after it, does not open its file again. It removes
// and never grants: a link created after the restore point is not in the restored database ("subject unknown"). An entry is untrusted
// input; one that does not read as a list of IDs is skipped as malformed.
func init() {
	journal.Register(journal.Handler{Domain: "storage", Events: []string{audit.EventFileLinkRevoked}, Apply: replayRevoked})
}

// revokedEntry reads the journal entry of file.link.revoked; ok is false for one that is no list of 1 to maxPerEvent IDs.
func revokedEntry(o journal.Object) (ids []string, reason string, ok bool) {
	var e struct {
		LinkIDs []string `json:"linkIds"`
		Reason  string   `json:"reason"`
	}
	if !o.Into(&e) || len(e.LinkIDs) == 0 || len(e.LinkIDs) > maxPerEvent {
		return nil, "", false
	}
	for _, id := range e.LinkIDs {
		if !journal.IsUUID(id) {
			return nil, "", false
		}
	}
	reason = ReasonRevoked
	if e.Reason == ReasonFileDeleted {
		reason = ReasonFileDeleted
	}
	return e.LinkIDs, reason, true
}

func replayRevoked(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	ids, reason, ok := revokedEntry(o)
	if !ok {
		return o.Malformed("linkIds is not a list of IDs"), nil
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return journal.Result{}, errForeignTx
	}
	qs := q.New(ptx)
	known, err := qs.FileLinksKnown(ctx, ids)
	if err != nil {
		return journal.Result{}, err
	}
	if known == 0 {
		return o.Result(journal.SubjectUnknown, ""), nil
	}
	ended, err := qs.FileLinksRevokeByID(ctx, q.FileLinksRevokeByIDParams{Ids: ids, Reason: reason})
	if err != nil {
		return journal.Result{}, err
	}
	if len(ended) == 0 {
		return o.Result(journal.AlreadyInEffect, ""), nil
	}
	return o.Result(journal.Applied, ""), nil
}
