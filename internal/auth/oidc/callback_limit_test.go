package oidc

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// countingRefuser refuses every request and counts how often it was asked.
type countingRefuser struct {
	asked   int
	buckets []string
}

func (c *countingRefuser) Allow(_ context.Context, bucket string) (bool, time.Duration) {
	c.asked++
	c.buckets = append(c.buckets, bucket)
	return false, time.Second
}

// The callback of the browser login counts per client address in auth.flow_callbacks before the statement that takes the flow
// row out of PostgreSQL (R-AUTH-038): a callback over the budget answers 429 and never reaches the database. The service here
// has no database, so reaching that statement would show as a panic of the nil pool. The start's limiter is not asked: the
// callback has a budget of its own, so it never spends the count its start took.
func TestR_AUTH_038_TheCallbackCountsPerAddressBeforeItsFlowLookup(t *testing.T) {
	starts, callbacks := &countingRefuser{}, &countingRefuser{}
	s := &Service{o: Options{Limiter: starts, CallbackLimiter: callbacks}, byID: map[string]*Provider{"corp": testProvider(t, nil)}}
	q := url.Values{"state": {strings.Repeat("A", 43)}, "code": {"c"}}
	var err error
	reachedDatabase := false
	func() {
		defer func() { reachedDatabase = recover() != nil }()
		_, err = s.Callback(context.Background(), CallbackInput{ProviderID: "corp", Query: q, ClientAddr: "2001:db8:5:6::1"})
	}()
	if reachedDatabase {
		t.Fatal("the callback reached the flow lookup before it was counted")
	}
	if callbacks.asked != 1 || callbacks.buckets[0] != "2001:db8:5:6::/64" {
		t.Fatalf("auth.flow_callbacks was asked %d times with %v, want once for the /64", callbacks.asked, callbacks.buckets)
	}
	if starts.asked != 0 {
		t.Fatalf("the callback spent %d counts of auth.flow_starts", starts.asked)
	}
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.RateLimited {
		t.Fatalf("the refused callback answered %v, want a 429 problem", err)
	}
}
