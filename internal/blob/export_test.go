package blob

import (
	"context"
	"io"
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

// Deletes is what the deletes of a collection run on copies came to: the keys done, and the number whose outcome is unknown.
type Deletes struct {
	Done    int
	Unknown int
}

// DeleteCopies runs collection's deletes of the objects of keys on every connection of conns, a copy of each key on each (step 4 of
// R-STOR-022).
func DeleteCopies(ctx context.Context, conns *Connections, keys ...string) (Deletes, error) {
	c := &Collector{conns: conns, log: slog.New(slog.DiscardHandler)}
	var copies []claimedCopy
	for _, conn := range conns.List() {
		for i, k := range keys {
			copies = append(copies, claimedCopy{d: Digest{byte(i + 1)}, conn: conn.ID(), key: k})
		}
	}
	var res GCResult
	gone, err := c.removeCopies(ctx, copies, &res)
	return Deletes{Done: len(gone), Unknown: res.Errors}, err
}

// SendReleased runs the deletes of released copies of keys on conn (Q-STOR-543) and returns how many are done and how many claims are
// taken back.
func SendReleased(ctx context.Context, conn *Connection, keys ...string) (done, back int) {
	c := &Collector{log: slog.New(slog.DiscardHandler)}
	var claimed []claimedCopy
	for i, k := range keys {
		claimed = append(claimed, claimedCopy{d: Digest{byte(i + 1)}, conn: conn.ID(), key: k})
	}
	out := c.sendReleased(ctx, conn, claimed)
	return len(out.done), len(out.back)
}

// VerifyStream runs verify over what write sends, as the commit of a staging object does (R-STOR-081), and returns the write's error and
// the verdict.
func VerifyStream(data []byte, verify func(io.Reader) error) (wrote, verdict error) {
	pr, pw := io.Pipe()
	ch := (&Store{log: slog.New(slog.DiscardHandler)}).verifyStream(pr, verify)
	_, wrote = pw.Write(data)
	return wrote, <-ch
}

// CutSpool leaves only the first n bytes of a body kept in memory, so that preparing a part beyond them panics.
func CutSpool(sp *Spooled, n int) { sp.data = sp.data[:n:n] }

// PartSlots is how many parts of multipart uploads the store sends at once, and how many of these slots are taken.
func PartSlots(s *Store) (slots, taken int) { return cap(s.parts), len(s.parts) }
