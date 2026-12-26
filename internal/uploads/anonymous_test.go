package uploads

import (
	"context"
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
)

func TestR_STOR_011_AnonymousCallersOfTwoAddressesShareNoSessionAndNoCap(t *testing.T) {
	f := newFixture(t)
	f.cfg.Uploads.MaxOpenSessions = 1
	f.cfg.Uploads.MaxStagedBytes = 4
	s := f.replica()
	ctx := context.Background()
	at := func(address string) Scope {
		return Scope{Addressed: f.sc.Addressed, Binding: f.sc.Binding, Principal: AnonymousKey(address)}
	}
	one, two := at("192.0.2.1"), at("2001:db8::/64")
	first, err := s.Start(ctx, 3, one, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(ctx, 3, one, 0, 0); errKind(err) != errs.RateLimited {
		t.Fatalf("a second session of the address at the cap of one: %v", err)
	}
	second, err := s.Start(ctx, 3, two, 0, 0)
	if err != nil {
		t.Fatalf("another address while the first is at its cap: %v", err)
	}

	if _, err := s.Append(ctx, first.ID, one, 0, strings.NewReader("data"), 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, first.ID, one, 4, strings.NewReader("more"), 0, 0); errKind(err) != errs.RateLimited {
		t.Fatalf("a chunk above the bytes the address may stage: %v", err)
	}
	if _, err := s.Append(ctx, second.ID, two, 0, strings.NewReader("data"), 0, 0); err != nil {
		t.Fatalf("a chunk of another address while the first stages its most: %v", err)
	}

	// The id of a session is worth nothing from another address.
	if _, err := s.Get(ctx, first.ID, two); errKind(err) != errs.NotFound {
		t.Errorf("Get from another address: %v", err)
	}
	if err := s.Abort(ctx, first.ID, two); errKind(err) != errs.NotFound {
		t.Errorf("Abort from another address: %v", err)
	}
	if _, err := s.Finalize(ctx, first.ID, one, -1, sha256.Sum256([]byte("data")), nil, 0, 0, f.commit); err != nil {
		t.Errorf("Finalize from the address itself: %v", err)
	}
}

func TestR_STOR_011_TheKeyOfAnAnonymousCallerIsNoPrincipalsID(t *testing.T) {
	key := AnonymousKey("192.0.2.1")
	id, err := uuid.Parse(key)
	if err != nil || id.String() != key || id.Version() != 8 || id.Variant() != uuid.RFC4122 {
		t.Fatalf("key %q: version %d, variant %s, err %v; want a UUID of version 8, which no principal and no token has", key, id.Version(), id.Variant(), err)
	}
	if again, other := AnonymousKey("192.0.2.1"), AnonymousKey("192.0.2.2"); again != key || other == key {
		t.Errorf("the key follows the address: %s, %s, another address %s", key, again, other)
	}
}

// The share of the spool stays one for all anonymous callers (R-STOR-004, H-14): only the sessions are told apart by address.
func TestR_STOR_004_TheSessionsOfEveryAnonymousCallerShareOneShareOfTheSpool(t *testing.T) {
	user := uuid.NewString()
	for principal, want := range map[string]string{
		"": blob.AnonymousUploader, AnonymousKey("192.0.2.1"): blob.AnonymousUploader, AnonymousKey("2001:db8::/64"): blob.AnonymousUploader,
		user: user,
	} {
		if got := (row{Principal: principal}).uploader(); got != want {
			t.Errorf("the uploader of a session of %q is %q, want %q", principal, got, want)
		}
	}
}
