package token

import (
	"context"
	"errors"
	"testing"
)

// TestR_STOR_112_ALinkInAHeaderIsAnUnknownToken: a link's secret is a credential of its route's path only (R-STOR-113): presented in
// Authorization it is a token that does not exist, refused before the cache and the table are asked, so it counts nothing against its
// address (R-AUTH-038), whatever form names it.
func TestR_STOR_112_ALinkInAHeaderIsAnUnknownToken(t *testing.T) {
	raw, err := Generate(TypeLNK)
	if err != nil {
		t.Fatal(err)
	}
	db := &downDB{}
	s := newTestService(t, db, &freshness{fresh: true}, nil)
	th := &askingThrottle{}
	if _, err := s.Check(context.Background(), raw, Request{Throttle: th}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("Check: %v", err)
	}
	if _, err := s.CheckSecretHash(context.Background(), Hash(raw), TypeLNK, Request{Throttle: th}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("CheckSecretHash: %v", err)
	}
	if db.reads != 0 || th.counted != 0 {
		t.Fatalf("%d reads, %d failures counted", db.reads, th.counted)
	}
}
