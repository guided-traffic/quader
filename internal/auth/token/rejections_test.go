package token

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// tokenRows is a store that holds token rows by the hash of their secret and counts what it was asked.
type tokenRows struct {
	downDB
	mu     sync.Mutex
	rows   map[[32]byte]q.IdentityTokenBySecretRow
	asked  int
	before func() // runs before each answer, outside the lock
}

func (d *tokenRows) Read(_ context.Context, fn func(q.DBTX) error) error { return fn(rowsTx{d: d}) }

func (d *tokenRows) set(raw string, change func(*q.IdentityTokenBySecretRow)) {
	r := q.IdentityTokenBySecretRow{
		ID: "t-" + Hint(raw), Type: raw[4:7], Scope: json.RawMessage(`{"inherit":true}`), OwnerID: "u1", OwnerKind: "user", OwnerName: "alice",
		OwnerStatus: string(principal.StatusActive), Hint: Hint(raw),
	}
	if change != nil {
		change(&r)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rows == nil {
		d.rows = map[[32]byte]q.IdentityTokenBySecretRow{}
	}
	d.rows[Hash(raw)] = r
}

func (d *tokenRows) reads() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.asked
}

type rowsTx struct {
	q.DBTX
	d *tokenRows
}

func (x rowsTx) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	if x.d.before != nil {
		x.d.before()
	}
	x.d.mu.Lock()
	defer x.d.mu.Unlock()
	x.d.asked++
	r, ok := x.d.rows[[32]byte(args[0].([]byte))]
	if !ok {
		return &oneRow{}, nil
	}
	return &oneRow{row: reflect.ValueOf(r), left: 1}, nil
}

// oneRow answers a query with the fields of one row struct, which the generated queries scan in their order.
type oneRow struct {
	pgx.Rows
	row  reflect.Value
	left int
}

func (r *oneRow) Next() bool { r.left--; return r.left >= 0 }
func (r *oneRow) Scan(dest ...any) error {
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(r.row.Field(i))
	}
	return nil
}
func (*oneRow) Err() error { return nil }
func (*oneRow) Close()     {}

// budget is a throttle that trips once it has counted its size, as the limiter does within a window.
type budget struct {
	mu            sync.Mutex
	size, counted int
}

func (b *budget) Exceeded(context.Context) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.counted >= b.size
}

func (b *budget) Count(context.Context) {
	b.mu.Lock()
	b.counted++
	b.mu.Unlock()
}

func (b *budget) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.counted
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newRowsService(t *testing.T, db principal.DB) (*Service, *clock) {
	t.Helper()
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Now()}
	return NewService(ServiceOptions{
		DB: db, Cache: reg, Gate: principal.Gate{Fresh: &freshness{fresh: true}, Bound: time.Minute},
		Tokens: config.AuthTokens{CacheTTL: time.Minute}, Now: c.now,
	}), c
}

func newRaw(t *testing.T, typ Type) string {
	t.Helper()
	raw, err := Generate(typ)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// rejectedRows are the tokens a lookup rejects, with the error of each.
func rejectedRows(t *testing.T, db *tokenRows) map[error]string {
	t.Helper()
	out := map[error]string{ErrUnknown: newRaw(t, TypePAT), ErrRevoked: newRaw(t, TypePAT), ErrExpired: newRaw(t, TypePAT)}
	db.set(out[ErrRevoked], func(r *q.IdentityTokenBySecretRow) { r.Revoked = true })
	db.set(out[ErrExpired], func(r *q.IdentityTokenBySecretRow) { r.Expired = true })
	return out
}

// TestR_AUTH_038_ARejectedTokenIsReadAndCountedOnceAWindow: a token a lookup rejected is answered from the replica's memory for the
// limiter's window, so a client that keeps sending it costs one read and one count, and nobody behind its address is throttled for it.
func TestR_AUTH_038_ARejectedTokenIsReadAndCountedOnceAWindow(t *testing.T) {
	db := &tokenRows{}
	for want, raw := range rejectedRows(t, db) {
		t.Run(want.Error(), func(t *testing.T) {
			s, now := newRowsService(t, db)
			th := &budget{size: 2}
			before := db.reads()
			send := func() {
				t.Helper()
				for range 5 {
					if _, err := s.Check(t.Context(), raw, Request{Throttle: th}); !errors.Is(err, want) {
						t.Fatalf("err = %v, want %v", err, want)
					}
				}
			}
			send()
			if n := db.reads() - before; n != 1 || th.count() != 1 {
				t.Fatalf("%d reads, %d counted, want one of each", n, th.count())
			}
			cold := newRaw(t, TypePAT)
			db.set(cold, nil)
			if _, err := s.Check(t.Context(), cold, Request{Throttle: th}); err != nil {
				t.Fatalf("another caller's token behind the address: %v", err)
			}
			th.Count(t.Context()) // the address is throttled now
			send()                // the true answer, not the throttle's
			before = db.reads()
			now.add(rejectionWindow)
			th.size = 10
			send()
			if n := db.reads() - before; n != 1 || th.count() != 3 {
				t.Fatalf("in the next window: %d reads, %d counted in all, want 1 and 3", n, th.count())
			}
		})
	}
}

// TestR_AUTH_038_ParallelSendsOfARejectedTokenAreOneReadAndOneCount: requests that arrive together share the lookup and its count,
// also when the one that started it goes away before the answer.
func TestR_AUTH_038_ParallelSendsOfARejectedTokenAreOneReadAndOneCount(t *testing.T) {
	db := &tokenRows{}
	raw := newRaw(t, TypePAT)
	s, _ := newRowsService(t, db)
	th := &budget{size: 100}

	reading, answer := make(chan struct{}), make(chan struct{})
	var once sync.Once
	db.before = func() { once.Do(func() { close(reading) }); <-answer }
	gone, leave := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() {
		_, err := s.Check(gone, raw, Request{Throttle: th})
		left <- err
	}()
	<-reading
	leave()
	var wg sync.WaitGroup
	for range 25 {
		wg.Go(func() {
			if _, err := s.Check(t.Context(), raw, Request{Throttle: th}); !errors.Is(err, ErrUnknown) {
				t.Errorf("err = %v", err)
			}
		})
	}
	close(answer)
	wg.Wait()
	<-left
	if db.reads() != 1 || th.count() != 1 {
		t.Fatalf("%d reads, %d counted, want one of each", db.reads(), th.count())
	}
}

// TestR_AUTH_038_DifferentRejectedTokensCountOneEach: the limit trips where it did.
func TestR_AUTH_038_DifferentRejectedTokensCountOneEach(t *testing.T) {
	db := &tokenRows{}
	s, _ := newRowsService(t, db)
	th := &budget{size: 5}
	for range th.size {
		if _, err := s.Check(t.Context(), newRaw(t, TypePAT), Request{Throttle: th}); !errors.Is(err, ErrUnknown) {
			t.Fatal(err)
		}
	}
	if _, err := s.Check(t.Context(), newRaw(t, TypePAT), Request{Throttle: th}); !errors.Is(err, ErrThrottled) || db.reads() != th.size {
		t.Fatalf("err = %v after %d reads, want the address throttled after %d", err, db.reads(), th.size)
	}
}

// TestR_AUTH_038_OnlyARejectedTokenIsRemembered: a disabled owner and a store that does not answer are read again and count nothing.
func TestR_AUTH_038_OnlyARejectedTokenIsRemembered(t *testing.T) {
	th := &budget{size: 1}
	db := &tokenRows{}
	raw := newRaw(t, TypePAT)
	db.set(raw, func(r *q.IdentityTokenBySecretRow) { r.OwnerStatus = string(principal.StatusDisabled) })
	s, _ := newRowsService(t, db)
	for range 3 {
		if _, err := s.Check(t.Context(), raw, Request{Throttle: th}); !errors.Is(err, ErrOwner) {
			t.Fatal(err)
		}
	}
	db.set(raw, nil)
	if _, err := s.Check(t.Context(), raw, Request{Throttle: th}); err != nil || db.reads() != 4 {
		t.Fatalf("once the owner is enabled: %v after %d reads", err, db.reads())
	}
	down := &downDB{}
	s, _ = newRowsService(t, down)
	for range 3 {
		if _, err := s.Check(t.Context(), raw, Request{Throttle: th}); err == nil {
			t.Fatal("a store that is down accepted the token")
		}
	}
	if down.reads != 3 || th.count() != 0 {
		t.Fatalf("%d reads, %d counted, want 3 and none", down.reads, th.count())
	}
}

// whileAsked is a throttle that runs a function when it is asked, between the memory of rejections and the lookup.
type whileAsked func()

func (f whileAsked) Exceeded(context.Context) bool { f(); return false }
func (whileAsked) Count(context.Context)           {}

// TestR_AUTH_038_AnEntryWithoutARejectionAcceptsNothing: an entry of the memory that holds no error, which nothing writes, is no answer:
// the lookup decides, and one that appears after the memory was asked is refused.
func TestR_AUTH_038_AnEntryWithoutARejectionAcceptsNothing(t *testing.T) {
	db := &tokenRows{}
	s, _ := newRowsService(t, db)
	valid, unknown := newRaw(t, TypePAT), newRaw(t, TypePAT)
	db.set(valid, nil)
	for _, raw := range []string{valid, unknown} {
		s.rejections.Set(lookupKey{hash: Hash(raw), typ: TypePAT}, rejected{})
	}
	if info, err := s.Check(t.Context(), valid, Request{}); err != nil || info.ID != "t-"+Hint(valid) || db.reads() != 1 {
		t.Errorf("a valid token: %+v, %v after %d reads, want the row's facts after one", info, err, db.reads())
	}
	if info, err := s.Check(t.Context(), unknown, Request{}); !errors.Is(err, ErrUnknown) || db.reads() != 2 {
		t.Errorf("an unknown token: %+v, %v after %d reads, want unknown after two", info, err, db.reads())
	}
	late := newRaw(t, TypePAT)
	write := whileAsked(func() { s.rejections.Set(lookupKey{hash: Hash(late), typ: TypePAT}, rejected{}) })
	if info, err := s.Check(t.Context(), late, Request{Throttle: write}); !errors.Is(err, ErrUnknown) {
		t.Errorf("an entry written before the lookup: %+v, %v, want unknown", info, err)
	}
}

// TestR_AUTH_038_TheMemoryOfRejectionsIsBounded: the memory holds a fixed number of entries, the one unused longest goes first.
func TestR_AUTH_038_TheMemoryOfRejectionsIsBounded(t *testing.T) {
	db := &tokenRows{}
	s, _ := newRowsService(t, db)
	for i := range maxRejections + 1 {
		if _, err := s.CheckSecretHash(t.Context(), [32]byte{byte(i), byte(i >> 8), 1}, TypePAT, Request{}); !errors.Is(err, ErrUnknown) {
			t.Fatal(err)
		}
	}
	if n := s.rejections.Len(); n != maxRejections {
		t.Fatalf("%d entries, want %d", n, maxRejections)
	}
}

// TestR_AUTH_023_AChangeThatNamesARejectedTokenEndsItsRejection: an Ollama key is known to its server before it is registered, and a
// declared token before it is stored, so the change that makes one valid ends the remembered rejection.
func TestR_AUTH_023_AChangeThatNamesARejectedTokenEndsItsRejection(t *testing.T) {
	for _, typ := range []Type{TypeOLK, TypeSAT} {
		t.Run(string(typ), func(t *testing.T) {
			db := &tokenRows{}
			s, _ := newRowsService(t, db)
			raw := newRaw(t, TypePAT)
			hash := Hash(raw)
			if _, err := s.CheckSecretHash(t.Context(), hash, typ, Request{}); !errors.Is(err, ErrUnknown) {
				t.Fatal(err)
			}
			db.set(raw, func(r *q.IdentityTokenBySecretRow) { r.Type = string(typ) })
			change, err := json.Marshal(principal.Change{Kind: principal.ChangeToken, Tokens: []principal.TokenRef{{ID: "k1", Hash: hex.EncodeToString(hash[:])}}})
			if err != nil {
				t.Fatal(err)
			}
			s.o.Cache.ApplyChange("auth", principal.ChangeVersion, change)
			if _, err := s.CheckSecretHash(t.Context(), hash, typ, Request{}); err != nil {
				t.Fatalf("after the registration: %v", err)
			}
		})
	}
}

// TestR_BAS_008_ARejectedBastionTokenIsReadAndCountedOnceAWindow: the same two rules at the recognition of a Bastion, whose throttle
// counts in a budget of its own: a value refused by its form counts nothing, a rejected token once.
func TestR_BAS_008_ARejectedBastionTokenIsReadAndCountedOnceAWindow(t *testing.T) {
	db := &tokenRows{}
	s, _ := newRowsService(t, db)
	th := &budget{size: 100}
	for _, raw := range []string{"qdr_bst_short", newRaw(t, TypePAT)} {
		if _, err := s.AuthenticateBastion(t.Context(), raw, Request{Throttle: th}); !errors.Is(err, ErrMalformed) {
			t.Fatal(err)
		}
	}
	if db.reads() != 0 || th.count() != 0 {
		t.Fatalf("refused by the form: %d reads, %d counted", db.reads(), th.count())
	}
	raw := newRaw(t, TypeBST)
	for range 5 {
		if _, err := s.AuthenticateBastion(t.Context(), raw, Request{Throttle: th}); !errors.Is(err, ErrUnknown) {
			t.Fatal(err)
		}
	}
	// The lookup of a Bastion token asks api_token and, for a hash it does not hold, the tokens of deleted registrations.
	if db.reads() != 2 || th.count() != 1 {
		t.Fatalf("%d reads, %d counted, want one lookup of 2 and one count", db.reads(), th.count())
	}
}
