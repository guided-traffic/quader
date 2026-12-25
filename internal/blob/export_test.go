package blob

import (
	"context"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
)

// MapStoreErr exposes the mapping of a store failure to the answer of a request.
func MapStoreErr(err error) error { return mapStoreErr(err) }

// PlaceByRecord runs the orphan sweep's placing of one object without a copy row on an encrypted connection (R-STOR-087,
// Q-STOR-314): its HeadObject, its record and the check of its name. ok is false for an object the sweep reports as foreign.
func PlaceByRecord(ctx context.Context, conn *Connection, key string) (d Digest, keyID string, stored int64, ok bool, err error) {
	s := &sweep{r: &run{c: &Collector{log: slog.New(slog.DiscardHandler)}}}
	info, err := conn.Objects().Head(ctx, key)
	if err != nil {
		return Digest{}, "", 0, false, err
	}
	keys, _ := conn.sealing()
	it, ok, err := s.placeOne(ctx, conn, keys, listed{o: object.Info{Key: key, Size: info.Size}}, info)
	return it.d, it.keyID, it.stored, ok, err
}

// AbortUploads runs the orphan sweep's step over the unfinished multipart uploads of one connection (R-STOR-026): how many it aborted,
// or would abort in a dry run, and how many keys outside the connection's families it left and counted.
func AbortUploads(ctx context.Context, conn *Connection, cutoff time.Time, dryRun bool) (aborted, foreign int, err error) {
	s := &sweep{r: &run{c: &Collector{log: slog.New(slog.DiscardHandler)}}, o: SweepOptions{DryRun: dryRun}}
	var res SweepConnectionResult
	err = s.abortUploads(ctx, conn, cutoff, &res)
	return res.MultipartAborted, res.ForeignKeys, err
}
