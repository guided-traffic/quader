package testenv

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// Replay applies one entry of the revocation journal to the stack's database with the handler its package registered, in one
// transaction, as a restore's replay does (R-HA-054); it reads no journal store. The test imports the package whose handler it needs.
func (s *Stack) Replay(event, entry string) journal.Result {
	s.tb.Helper()
	res, err := ReplayEntry(s.pg, event, entry)
	if err != nil {
		s.tb.Fatalf("replay %s: %v", event, err)
	}
	return res
}

// ReplayEntry is [Stack.Replay] for a suite with an environment of its own. Like a restore, it notifies no change area: the next
// `quader migrate` does, and so does a replica's re-read of what it changed.
func ReplayEntry(db config.Database, event, entry string) (journal.Result, error) {
	h, ok := journal.HandlerFor(event)
	if !ok {
		return journal.Result{}, errNoHandler(event)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg, err := postgres.Open(ctx, db, "it-replay", meta.RoleWeb, Quiet())
	if err != nil {
		return journal.Result{}, err
	}
	defer pg.Close()
	// An object's id and time, as the journal store gives them: a handler records them with what it writes (npm's journal tombstone).
	h32 := RandHex(16)
	id := h32[:8] + "-" + h32[8:12] + "-4" + h32[13:16] + "-8" + h32[17:20] + "-" + h32[20:]
	o := journal.Object{V: journal.Version, ID: id, At: time.Now().UTC(), Event: event, Entry: []byte(entry)}
	// The platform's entries of a removal and a restore act through the restore's item store with every format's storage hooks
	// (storage.md Q-STOR-792), whose events the replay records as the restore does.
	rec, err := audit.New(audit.Options{DB: pg, Replica: "it-replay"})
	if err != nil {
		return journal.Result{}, err
	}
	content, err := app.ReplayContent(&config.Config{Database: db}, Quiet())(ctx, pg, rec)
	if err != nil {
		return journal.Result{}, err
	}
	var res journal.Result
	err = pg.InTx(ctx, func(tx meta.Tx) error {
		var err error
		res, err = h.Apply(ctx, tx, journal.Env{Now: time.Now(), Content: content}, o)
		return err
	})
	return res, err
}

type errNoHandler string

func (e errNoHandler) Error() string { return "no replay handler for " + string(e) }
