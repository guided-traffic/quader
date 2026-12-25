package agent

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The setting's rules without PostgreSQL: the store's apply is the write's decision, the transaction around it is the integration
// area agent's. Milliseconds, no data.

func testRing(t *testing.T) *secrets.KeyRing {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(b)), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{path}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func field(t *testing.T, err error) (int, string, string) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || len(e.Fields) == 0 {
		t.Fatalf("not a field error: %v", err)
	}
	return e.Status(), e.Fields[0].Pointer, e.Fields[0].Rule()
}

func ptr[T any](v T) *T { return &v }

// applied is the decision of a write without its transaction: the row a patch makes, and the field errors it collected.
func applied(s *Store, cur stored, p Patch) (stored, []string, error) {
	var f fields
	next, changes, err := s.apply(&f, cur, p)
	if err == nil {
		err = f.err()
	}
	return next, changes, err
}

// defaults is the row of a new installation, as the migration writes it.
func defaults() stored {
	return stored{
		turns: DefaultTurnsPerDay, tokens: DefaultTokensPerDay, retention: DefaultUsageRetentionDays, signedIn: true,
		anon: AnonymousLimits{TurnsPerHour: DefaultAnonymousTurnsPerHour, TokensPerDay: DefaultAnonymousTokensPerDay, TurnsAtOnce: DefaultAnonymousTurnsAtOnce},
	}
}

func TestR_AGENT_001_TheEndpointIsHTTPSOrHTTPToLoopback(t *testing.T) {
	for _, ok := range []string{"https://models.example.com/v1", "http://127.0.0.1:8000/v1", "http://localhost:8000/v1", "http://[::1]:8000/v1"} {
		if _, err := CheckEndpoint("/endpointUrl", ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	_, err := CheckEndpoint("/endpointUrl", "http://10.0.0.5:8000/v1")
	if st, p, code := field(t, err); st != http.StatusBadRequest || p != "/endpointUrl" || code != errs.ReasonHTTPS.String() {
		t.Errorf("http to 10.0.0.5: %d %s %s", st, p, code)
	}
	for _, bad := range []string{"ftp://x/v1", "https://user:pw@x/v1", "https://x/v1?k=1", "/v1", "https://x/v1#f"} {
		if _, err := CheckEndpoint("/endpointUrl", bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestR_AGENT_001_TheKeyIsSealedAndKeptOnlyForItsAddress(t *testing.T) {
	s := NewStore(Options{Ring: testRing(t)})
	cur := defaults()
	key := observability.Secret("stub-" + strings.Repeat("v", 24))
	next, changes, err := applied(s, cur, Patch{EndpointURL: ptr("https://models.example.com/v1"), Model: ptr("m"), Key: &SecretInput{Value: &key}})
	if err != nil {
		t.Fatal(err)
	}
	if next.sealed == "" || strings.Contains(next.sealed, key.Reveal()) || strings.Join(changes, ",") != "endpointUrl,model,apiKey" {
		t.Fatalf("sealed %q, changes %v", next.sealed, changes)
	}
	// Another path, and the scheme's port written out, keep the key.
	for _, same := range []string{"https://models.example.com/v2", "https://models.example.com:443/v1"} {
		if _, _, err := applied(s, next, Patch{EndpointURL: ptr(same)}); err != nil {
			t.Fatalf("%s: %v", same, err)
		}
	}
	// Another host or port does not (Q-AGENT-28).
	for _, other := range []string{"https://other.example.com/v1", "https://models.example.com:8443/v1"} {
		_, _, err = applied(s, next, Patch{EndpointURL: ptr(other)})
		if st, p, code := field(t, err); st != http.StatusUnprocessableEntity || p != "/apiKey" || code != errs.ReasonValueNeeded.String() {
			t.Errorf("%s: %d %s %s", other, st, p, code)
		}
	}
	// An endpoint removed takes the key with it.
	gone, _, err := applied(s, next, Patch{EndpointURL: ptr("")})
	if err != nil || gone.sealed != "" {
		t.Errorf("endpoint removed: %+v, %v", gone, err)
	}
	// A key without an endpoint is refused.
	if _, _, err := applied(s, cur, Patch{Key: &SecretInput{Value: &key}}); err == nil {
		t.Error("a key without an endpoint was accepted")
	}
	// A reference binds the endpoint's host by its folder.
	_, _, err = applied(s, cur, Patch{EndpointURL: ptr("https://models.example.com/v1"), Key: &SecretInput{Ref: &repository.SecretRef{File: "other.example/key"}}})
	if _, p, code := field(t, err); p != "/apiKey/secretRef" || code != errs.ReasonCredentialHost.String() {
		t.Errorf("a reference of another domain: %s %s", p, code)
	}
	bound, _, err := applied(s, cur, Patch{EndpointURL: ptr("https://models.example.com/v1"), Key: &SecretInput{Ref: &repository.SecretRef{File: "example.com/key"}}})
	if err != nil {
		t.Fatalf("a reference of the parent domain: %v", err)
	}
	// A stored reference is bound by its folder alone: it stays on another port and another host below its domain, and nowhere else.
	for _, below := range []string{"https://models.example.com:8443/v1", "https://other.example.com/v1"} {
		if next, _, err := applied(s, bound, Patch{EndpointURL: ptr(below)}); err != nil || next.ref != bound.ref {
			t.Errorf("a stored reference on %s: %q, %v", below, next.ref, err)
		}
	}
	_, _, err = applied(s, bound, Patch{EndpointURL: ptr("https://models.example.net/v1")})
	if _, p, code := field(t, err); p != "/apiKey/secretRef" || code != errs.ReasonCredentialHost.String() {
		t.Errorf("a stored reference outside its domain: %s %s", p, code)
	}
}

func TestR_AGENT_009_TheLimitsHaveBounds(t *testing.T) {
	s := NewStore(Options{})
	cur := defaults()
	_, _, err := applied(s, cur, Patch{TurnsPerDay: ptr(0), TokensPerDay: ptr(int64(10))})
	e, _ := errs.As(err)
	if e == nil || len(e.Fields) != 2 || e.Fields[0].Pointer != "/limits/turnsPerDay" || e.Fields[1].Pointer != "/limits/tokensPerDay" {
		t.Fatalf("%v", err)
	}
	next, changes, err := applied(s, cur, Patch{TurnsPerDay: ptr(2)})
	if err != nil || next.turns != 2 || strings.Join(changes, ",") != "limits" {
		t.Fatalf("%+v %v %v", next, changes, err)
	}
}

func TestR_AGENT_001_ATestSendsTheStoredKeyOnlyToItsHost(t *testing.T) {
	s := NewStore(Options{})
	u, _ := url.Parse("https://models.example.com/v1")
	v := observability.Secret("value")
	got, err := s.TestKey(t.Context(), u, &SecretInput{Value: &v}, false)
	if err != nil || got != v {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := s.TestKey(t.Context(), u, nil, false); err != nil || got != "" {
		t.Fatalf("no key: %q %v", got, err)
	}
	bad := observability.Secret("a\nb")
	if _, err := s.TestKey(t.Context(), u, &SecretInput{Value: &bad}, false); err == nil {
		t.Fatal("a key with a line break was accepted")
	}
}

func TestR_AGENT_009_TheDayEndsAtMidnightUTC(t *testing.T) {
	now := mustTime(t, "2026-12-16T22:30:00Z")
	err := limitReached(now, false)
	e, _ := errs.As(err)
	if e == nil || e.Status() != http.StatusTooManyRequests || e.Code != errs.CodeAgentLimitReached || e.RetryAfter.Hours() != 1.5 {
		t.Fatalf("%+v", e)
	}
	if Day(now) != "2026-12-16" {
		t.Fatal(Day(now))
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
