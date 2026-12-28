// Package docstamp keeps the dates of the documents a format makes at the request (internal/formats/docstamp) in the table
// document_stamps (migration 00397, internal/meta/postgres/queries/document_stamps.sql): one date per document for every replica, by the
// database's clock. The data ports of the formats that date documents embed [Stamps].
package docstamp

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A restored installation starts without rows: each document is dated anew, later than any date a client holds, which costs it one full
// answer.
func init() { tables.Register("document_stamps", tables.Transient, tables.Options{}) }

// Stamps implements the Port of internal/formats/docstamp.
type Stamps struct{ DB meta.Runner }

var errForeignTx = errors.New("docstamp: the transaction is not one of internal/meta/postgres")

// DocumentDate implements the port: one read while the document keeps its bytes; new bytes are dated in the same transaction, which
// also deletes dates past their age.
func (s Stamps) DocumentDate(ctx context.Context, document, content [sha256.Size]byte) (time.Time, error) {
	var at time.Time
	err := s.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		qs := q.New(ptx)
		kept, err := qs.DocumentStamp(ctx, q.DocumentStampParams{Document: document[:], Content: content[:]})
		if err != nil {
			return err
		}
		if len(kept) > 0 {
			at = kept[0].Time
			return nil
		}
		dated, err := qs.DocumentStampPut(ctx, q.DocumentStampPutParams{Document: document[:], Content: content[:]})
		if err != nil {
			return err
		}
		at = dated.Time
		return qs.DocumentStampsPrune(ctx)
	})
	return at.UTC(), err
}
