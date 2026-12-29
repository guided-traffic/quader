//go:build integration

package identity

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/ollamakey"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// serverKey is the public key line of an Ollama server's key made from a phrase, as `~/.ollama/id_ed25519.pub` holds it.
func serverKey(t *testing.T, phrase string) (string, ollamakey.Key) {
	t.Helper()
	seed := sha256.Sum256([]byte(phrase))
	pub, err := ssh.NewPublicKey(ed25519.NewKeyFromSeed(seed[:]).Public())
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " ollama@" + strings.ReplaceAll(phrase, " ", "-")
	k, err := ollamakey.ParsePublicKey(line)
	if err != nil {
		t.Fatal(err)
	}
	return line, k
}

func TestR_AUTH_049_AKeyDerivedFromATokenEndsWithIt(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	s := a.serve(e, apitest.New(t, v1.EmbeddedYAML()))
	ctx := context.Background()
	alice, bob := a.user("alice"), a.user("bob")
	secs := int64(7200)
	parent := a.pat(alice, func(r *token.CreateRequest) { r.TTL.Seconds = &secs })
	line, key := serverKey(t, "gpu server")

	// Alice registers the server's key with her personal token: the key is derived from the token, within its expiry.
	rp := s.call(post, "/api/v1/ollama-keys", parent.Secret, map[string]any{"publicKey": line, "description": "lab"}, idemHd, "k-1")
	want(t, rp, 201, "")
	got := rp.json(t)
	id := str(got, "id")
	if str(got, "fingerprint") != key.Fingerprint() || str(got, "comment") != "ollama@gpu-server" || str(got, "state") != "active" {
		t.Fatalf("%s", rp.Body)
	}
	rec, err := a.tokens.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Type != token.TypeOLK || rec.DerivedFrom != parent.Record.ID || rec.ExpiresAt == nil || rec.ExpiresAt.After(*parent.Record.ExpiresAt) {
		t.Fatalf("%+v", rec)
	}
	if items := list(t, s.call(get, "/api/v1/ollama-keys", parent.Secret, nil)); len(items) != 1 || str(items[0], "id") != id {
		t.Fatalf("list: %v", items)
	}
	// The token list shows tokens; the key is listed there only when its type is asked for.
	if items := list(t, s.call(get, "/api/v1/tokens", parent.Secret, nil)); len(items) != 1 || str(items[0], "id") != parent.Record.ID {
		t.Fatalf("tokens: %v", items)
	}
	if items := list(t, s.call(get, "/api/v1/tokens?type=olk", parent.Secret, nil)); len(items) != 1 || str(items[0], "hint") != key.Fingerprint() {
		t.Fatalf("tokens of type olk: %v", items)
	}
	info, err := a.tokens.CheckSecretHash(ctx, key.Hash(), token.TypeOLK, token.Request{})
	if err != nil || info.ID != id || info.Owner.ID != alice.ID {
		t.Fatalf("the key by its hash: %+v %v", info, err)
	}
	// The audit log names the key by its description, never by its fingerprint, which the event's details keep (R-UI-283).
	subjectOf(t, a.rec.named(audit.EventTokenCreated), id, "lab", key.Fingerprint())

	// Another user is refused the active key, without learning whose it is; an RSA key is no Ollama key.
	bobPAT := a.pat(bob)
	rp = s.call(post, "/api/v1/ollama-keys", bobPAT.Secret, map[string]any{"publicKey": line, "description": "mine"})
	want(t, rp, 409, errs.CodeConflict)
	if strings.Contains(string(rp.Body), "alice") {
		t.Fatalf("the conflict names the owner: %s", rp.Body)
	}
	want(t, s.call(post, "/api/v1/ollama-keys", bobPAT.Secret, map[string]any{
		"publicKey": "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQC0 x", "description": "rsa",
	}), 422, errs.CodeValidation)

	// The key ends with the token it was derived from.
	if _, err := a.tokens.Revoke(ctx, admin, parent.Record.ID, token.ReasonOwner); err != nil {
		t.Fatal(err)
	}
	rec, _ = a.tokens.Get(ctx, id)
	if rec.State != "revoked" || rec.RevocationReason != token.ReasonParentRevoked {
		t.Fatalf("the key after its token's revocation: %s %s", rec.State, rec.RevocationReason)
	}
	// The revocation names the key by its description, its fingerprint a detail, and the token it came from by its hint.
	subjectOf(t, a.rec.named(audit.EventTokenRevoked), id, "lab", key.Fingerprint())
	subjectOf(t, a.rec.named(audit.EventTokenRevoked), parent.Record.ID, parent.Record.Hint, "")
	if _, err := a.tokens.CheckSecretHash(ctx, key.Hash(), token.TypeOLK, token.Request{}); !errors.Is(err, token.ErrRevoked) {
		t.Fatalf("the revoked key: %v", err)
	}
	subjectOf(t, a.rec.named(audit.EventTokenRejected), id, "lab", "")

	// A revoked key's row gives way to a new registration of the same key.
	rp = s.call(post, "/api/v1/ollama-keys", bobPAT.Secret, map[string]any{"publicKey": line, "description": "mine now"})
	want(t, rp, 201, "")
	if info, err := a.tokens.CheckSecretHash(ctx, key.Hash(), token.TypeOLK, token.Request{}); err != nil || info.Owner.ID != bob.ID {
		t.Fatalf("the key registered again, right after its refusal (R-AUTH-023): %+v %v", info, err)
	}
	if _, err := a.tokens.Get(ctx, id); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("the replaced row: %v", err)
	}
	want(t, s.call(del, "/api/v1/ollama-keys/"+str(rp.json(t), "id"), bobPAT.Secret, nil), 204, "")
}

// subjectOf fails unless the one event of the token id among events names it name and carries the fingerprint in its details ("" for an
// event without one).
func subjectOf(t *testing.T, events []audit.Event, id, name, fingerprint string) {
	t.Helper()
	for _, ev := range events {
		if ev.Subject.ID != id {
			continue
		}
		var d struct{ Fingerprint string }
		if err := json.Unmarshal(ev.Details, &d); err != nil {
			t.Fatal(err)
		}
		if ev.Subject.Name != name || d.Fingerprint != fingerprint {
			t.Fatalf("%s names the key %q with the fingerprint %q in its details, want %q and %q", ev.Type, ev.Subject.Name, d.Fingerprint, name, fingerprint)
		}
		return
	}
	t.Fatalf("no event of the key %s among %d", id, len(events))
}
