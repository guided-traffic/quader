package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
)

// addressThrottle is the throttle of one address with a budget of limit rejected credentials.
type addressThrottle struct{ limit, counted int }

func (a *addressThrottle) Exceeded(context.Context) bool { return a.counted >= a.limit }
func (a *addressThrottle) Count(context.Context)         { a.counted++ }

type markers map[string]bool

func (m markers) Mark(_ context.Context, h []byte) error { m[string(h)] = true; return nil }
func (m markers) Seen(_ context.Context, h []byte) bool  { return m[string(h)] }

// TestR_AUTH_038_ACookieThatNamesNoSessionCountsTowardItsAddress: a well-formed cookie without a row is a rejected credential of its
// address, for a person's request and a background one alike; at the budget the address looks nothing up any more, but a session of
// the replica's cache or one validated a short time ago goes on. Unit, microseconds, no database.
func TestR_AUTH_038_ACookieThatNamesNoSessionCountsTowardItsAddress(t *testing.T) {
	now := time.Now()
	row := func(id string) *entry {
		return &entry{entryRow: entryRow{id: id, principalID: "u", absDeadline: now.Add(time.Hour), idle: time.Hour}, lastSeen: now}
	}
	setup := func(t *testing.T) (*Store, map[string]*entry, map[string]error, *int) {
		t.Helper()
		reg, err := cache.NewRegistry(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		rows, refused, reads := map[string]*entry{}, map[string]error{}, new(int)
		// The gate is closed, so that every lookup is the shared read of the row.
		s := &Store{flights: map[string]*flight{}, o: Options{RevocationBound: time.Minute, Fresh: staleGate{}, Recent: markers{}}}
		s.cache = registerCache(reg, time.Minute, 10)
		s.fillHook = func(_ context.Context, key string) (*entry, error) {
			*reads++
			if err := refused[key]; err != nil {
				return nil, err
			}
			if e := rows[key]; e != nil {
				return e, nil
			}
			return nil, errNoRow
		}
		return s, rows, refused, reads
	}
	ctx := context.Background()
	for name, background := range map[string]bool{"a person's request": false, "a background request": true} {
		t.Run("R-AUTH-038 "+name+" with an unknown cookie counts, and the budget ends the lookups", func(t *testing.T) {
			s, _, _, reads := setup(t)
			th := &addressThrottle{limit: 3}
			for i := range 3 {
				if _, err := s.Check(ctx, NewSecret(), Request{Background: background, Throttle: th}); !errors.Is(err, ErrInvalid) || th.counted != i+1 {
					t.Fatalf("cookie %d: %v, %d counted", i+1, err, th.counted)
				}
			}
			if _, err := s.Check(ctx, NewSecret(), Request{Background: background, Throttle: th}); !errors.Is(err, ErrThrottled) || *reads != 3 || th.counted != 3 {
				t.Fatalf("at the budget: %v after %d reads, %d counted", err, *reads, th.counted)
			}
		})
	}
	t.Run("R-AUTH-038 the cookie of a session that ended and a malformed one do not count", func(t *testing.T) {
		s, _, refused, _ := setup(t)
		th := &addressThrottle{limit: 3}
		ended := NewSecret()
		refused[string(Hash(ended))] = errGone
		for _, c := range []string{ended, ended, "not-a-secret"} {
			if _, err := s.Check(ctx, c, Request{Throttle: th}); !errors.Is(err, ErrInvalid) {
				t.Fatalf("%v", err)
			}
		}
		if th.counted != 0 {
			t.Fatalf("%d counted", th.counted)
		}
	})
	t.Run("R-AUTH-038 a throttled address goes on with a session validated before, and starts none it has not shown", func(t *testing.T) {
		s, rows, _, reads := setup(t)
		th := &addressThrottle{limit: 1}
		known, unseen, cached := NewSecret(), NewSecret(), NewSecret()
		rows[string(Hash(known))], rows[string(Hash(unseen))] = row("known"), row("unseen")
		if info, err := s.Check(ctx, known, Request{Throttle: th}); err != nil || info.ID != "known" {
			t.Fatalf("%+v %v", info, err)
		}
		th.counted = 1
		if info, err := s.Check(ctx, known, Request{Throttle: th}); err != nil || info.ID != "known" {
			t.Fatalf("a session with a marker: %+v %v", info, err)
		}
		if _, err := s.Check(ctx, unseen, Request{Throttle: th}); !errors.Is(err, ErrThrottled) || *reads != 2 {
			t.Fatalf("a session without one: %v after %d reads", err, *reads)
		}
		s.o.Fresh = freshGate{}
		s.cache.Set(string(Hash(cached)), row("cached"))
		if info, err := s.Check(ctx, cached, Request{Throttle: th}); err != nil || info.ID != "cached" || *reads != 2 {
			t.Fatalf("a session of the replica's cache: %+v %v after %d reads", info, err, *reads)
		}
	})
}
