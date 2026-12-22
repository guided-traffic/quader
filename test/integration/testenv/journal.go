package testenv

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/ship"
)

// JournalEntry is one entry of the revocation journal (ha-and-helm.md R-HA-054).
type JournalEntry struct {
	ID    string
	Event string
	Entry map[string]any
	// Raw is the entry as JSON, for a test that hands it on (a replay) or decodes it into a type of its own.
	Raw json.RawMessage
	// Shipped is true for an entry read from the object store: the shipper had moved it out of revocation_outbox.
	Shipped bool
}

// JournalAuth signs and opens the journal entries of the stack's installation with its default key ring, as its worker does (R-HA-054): a
// test that ships or replays them, or plants a signed one.
func (s *Stack) JournalAuth(tb testing.TB) *journal.Authenticator {
	tb.Helper()
	keys, err := s.KeyRing(tb).Derive(journal.KeyPurpose, journal.KeySize)
	if err != nil {
		tb.Fatalf("the journal's keys: %v", err)
	}
	a, err := journal.NewAuthenticator(keys, s.Text(`SELECT value #>> '{}' FROM system_state WHERE key = 'installation_id'`))
	if err != nil {
		tb.Fatal(err)
	}
	return a
}

// Journal returns the entries of the revocation journal with the event, every entry for an empty event, in id order, wherever each stands
// when it is read: a row of revocation_outbox, or the object the shipper wrote below <prefix>/_journal/revocations/ of the stack's
// connection.
//
// A change writes its entry into the outbox in its own transaction; a replica of the role worker or all ships it within
// backup.revocation_journal.ship_interval and deletes the row (R-HA-054 "Outbox and shipping", Q-HA-544). A count of the outbox alone
// therefore depends on whether the shipper ran in between. Journal reads the outbox first and the store second, and the shipper
// writes the object before it deletes the row, so every entry committed before the call is found and one shipped between the two
// reads counts once. It waits for nothing. A stack with backup.revocation_journal.enabled false deletes the rows unshipped, which no
// read can see.
func (s *Stack) Journal(tb testing.TB, event string) []JournalEntry {
	tb.Helper()
	var out []JournalEntry
	seen := map[string]bool{}
	s.Query(`SELECT id::text, event, entry::text FROM revocation_outbox WHERE $1 = '' OR event = $1`, func(r pgx.Rows) error {
		var e JournalEntry
		var raw string
		if err := r.Scan(&e.ID, &e.Event, &raw); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &e.Entry); err != nil {
			return fmt.Errorf("the entry of outbox row %s: %w", e.ID, err)
		}
		e.Raw = json.RawMessage(raw)
		seen[e.ID] = true
		out = append(out, e)
		return nil
	}, event)

	c, prefix := s.objects(tb)
	auth := s.JournalAuth(tb)
	store := ship.NewConnectionStore(c, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := store.List(ctx, journal.ListPrefix(prefix), func(key string) error {
		id, ok := journal.ParseKey(prefix, key)
		if !ok || seen[id] {
			return nil
		}
		body, err := store.Get(ctx, key)
		if err != nil {
			return err
		}
		o, err := auth.Open(body)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if event != "" && o.Event != event {
			return nil
		}
		e := JournalEntry{ID: o.ID, Event: o.Event, Raw: o.Entry, Shipped: true}
		if err := json.Unmarshal(o.Entry, &e.Entry); err != nil {
			return fmt.Errorf("the entry of %s: %w", key, err)
		}
		seen[o.ID] = true
		out = append(out, e)
		return nil
	})
	if err != nil {
		tb.Fatalf("reading the revocation journal in the object store: %v", err)
	}
	slices.SortFunc(out, func(a, b JournalEntry) int { return strings.Compare(a.ID, b.ID) })
	return out
}
