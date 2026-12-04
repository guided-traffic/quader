package secrets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// askedCounter fails the walk when it is asked about a column it must never see.
type askedCounter struct {
	forbidden Column
	counts    map[string]map[string]int64
}

func (a askedCounter) CountSealed(_ context.Context, c Column) (map[string]int64, error) {
	if c == a.forbidden {
		return nil, fmt.Errorf("the walk asked about the session-bound column %s", c)
	}
	return a.counts[c.String()], nil
}

// TestR_AUTH_047_SessionSealedAccess is the cryptographic binding of a connected account's access to the session that connected
// it (identity-and-authentication.md R-AUTH-047, Q-AUTH-613): what each party alone holds does not open it.
func TestR_AUTH_047_SessionSealedAccess(t *testing.T) {
	resetRegistry(t)
	col := RegisterSessionBound("user_ci_account_token", "session_id,account_id", "sealed")
	plain := Register("repository_secrets", "repo_id,field", "sealed")
	const purpose = "quader ci-account v1"
	cookie := strings.Repeat("A", 43)
	other := strings.Repeat("B", 43)
	row := Row("session-1", "account-1")
	binding := []string{"session-1", "principal-1", "github", "account-1"}
	r := ring(t, "k1", "k1")
	s, err := r.SessionSealer(purpose)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := s.Seal(col, row, cookie, binding, []byte("ghu_secretvalue"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("the cookie of the session opens it", func(t *testing.T) {
		pt, err := s.Open(col, row, cookie, binding, sealed)
		if err != nil || string(pt) != "ghu_secretvalue" {
			t.Fatalf("open = %q, %v", pt, err)
		}
		if !strings.HasPrefix(sealed, "v1:k1:") || strings.Contains(sealed, "ghu_") {
			t.Errorf("envelope %q", sealed)
		}
	})

	t.Run("the database and the key ring without the cookie do not open it", func(t *testing.T) {
		// What PostgreSQL holds of the cookie is its SHA-256; the ring's own open refuses the column.
		sum := sha256.Sum256([]byte(cookie))
		for _, guess := range []string{"", string(sum[:]), hex.EncodeToString(sum[:])} {
			if _, err := s.Open(col, row, guess, binding, sealed); err == nil {
				t.Errorf("opened with %q", guess)
			}
		}
		if _, err := r.Open(col, row, sealed); !errors.Is(err, ErrUnregistered) {
			t.Errorf("KeyRing.Open = %v, want ErrUnregistered", err)
		}
		if _, err := r.Seal(col, row, []byte("x")); !errors.Is(err, ErrUnregistered) {
			t.Errorf("KeyRing.Seal = %v, want ErrUnregistered", err)
		}
	})

	t.Run("another session's cookie, row or binding does not open it", func(t *testing.T) {
		cases := map[string]func() error{
			"other cookie": func() error { _, err := s.Open(col, row, other, binding, sealed); return err },
			"other row": func() error {
				_, err := s.Open(col, Row("session-2", "account-1"), cookie, binding, sealed)
				return err
			},
			"other principal": func() error {
				_, err := s.Open(col, row, cookie, []string{"session-1", "principal-2", "github", "account-1"}, sealed)
				return err
			},
			"other account": func() error {
				_, err := s.Open(col, row, cookie, []string{"session-1", "principal-1", "github", "account-2"}, sealed)
				return err
			},
		}
		for name, open := range cases {
			if err := open(); !errors.Is(err, ErrAuthentication) {
				t.Errorf("%s: %v, want ErrAuthentication", name, err)
			}
		}
	})

	t.Run("a cookie and the row without the key ring do not open it", func(t *testing.T) {
		stranger, err := ring(t, "k9", "k9").SessionSealer(purpose)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stranger.Open(col, row, cookie, binding, sealed); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("open with a ring without k1 = %v, want ErrUnknownKey", err)
		}
		// Another ring with the same key ID but other material: the salt differs.
		if _, err := ringWithFill(t, "k1", 99).mustSealer(t, purpose).Open(col, row, cookie, binding, sealed); !errors.Is(err, ErrAuthentication) {
			t.Errorf("open with other material under k1 = %v, want ErrAuthentication", err)
		}
	})

	t.Run("the salt is per key ID and another purpose's salt does not open it", func(t *testing.T) {
		rotated := ring(t, "k2", "k1", "k2")
		rs := rotated.mustSealer(t, purpose)
		if pt, err := rs.Open(col, row, cookie, binding, sealed); err != nil || string(pt) != "ghu_secretvalue" {
			t.Errorf("open after rotation = %q, %v", pt, err)
		}
		again, err := rs.Seal(col, row, cookie, binding, []byte("ghu_secretvalue"))
		if err != nil || !strings.HasPrefix(again, "v1:k2:") {
			t.Errorf("seal after rotation = %q, %v", again, err)
		}
		if _, err := r.mustSealer(t, "quader other purpose v1").Open(col, row, cookie, binding, sealed); !errors.Is(err, ErrAuthentication) {
			t.Errorf("open under another purpose = %v", err)
		}
	})

	t.Run("an ordinary sealed column is refused", func(t *testing.T) {
		if _, err := s.Seal(plain, Row("1", "f"), cookie, binding, []byte("x")); !errors.Is(err, ErrUnregistered) {
			t.Errorf("seal of a ring column = %v", err)
		}
		if _, err := s.Seal(col, row, "short", binding, []byte("x")); !errors.Is(err, ErrNoSessionSecret) {
			t.Errorf("seal without a cookie = %v", err)
		}
	})

	t.Run("RequireKeys at start-up and the per-key counts never walk the column", func(t *testing.T) {
		if slices.Contains(Columns(), col) {
			t.Fatal("Columns lists the session-bound column")
		}
		if got := SessionBoundColumns(); len(got) != 1 || got[0] != col {
			t.Fatalf("SessionBoundColumns = %v", got)
		}
		// A row sealed under a key the ring has since lost stays out of the counts, so the start-up check passes.
		st, err := r.StatusWithCounts(context.Background(), askedCounter{forbidden: col, counts: map[string]map[string]int64{
			plain.String(): {"k1": 1},
		}})
		if err != nil {
			t.Fatal(err)
		}
		var referenced []string
		for _, k := range st.Keys {
			if k.SealedValues != nil && *k.SealedValues > 0 {
				referenced = append(referenced, k.KeyID)
			}
		}
		if err := r.RequireKeys("database", referenced); err != nil {
			t.Errorf("RequireKeys = %v", err)
		}
	})
}

func ringWithFill(t *testing.T, id string, fill byte) *KeyRing {
	t.Helper()
	dir := t.TempDir()
	r, err := Load(config.Secrets{EncryptionKeyFiles: []string{writeKey(t, dir, id, fill)}, ActiveKeyID: id})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *KeyRing) mustSealer(t *testing.T, purpose string) *SessionSealer {
	t.Helper()
	s, err := r.SessionSealer(purpose)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
