package store

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/trust"
)

func publicKeyMaterial(t *testing.T) anchors.Material {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{{
		PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
	}}}}
}

func fields(t *testing.T, err error) []errs.FieldError {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Invalid || e.Code != errs.CodeValidation {
		t.Fatalf("want validation_failed, got %v", err)
	}
	return e.Fields
}

// TestR_SIG_015_TheChecksOnSaveAnswerAtTheMember: a create is refused before any write with the member's pointer and the code of
// R-SIG-015: a key out of its pattern, an unknown kind, a scope the API does not create, and a private key in the material
// (secret_material at the member that holds it).
func TestR_SIG_015_TheChecksOnSaveAnswerAtTheMember(t *testing.T) {
	s := New(Options{})
	ctx := context.Background()
	_, err := s.CreateAnchor(ctx, audit.Actor{}, signatures.AnchorInput{Scope: anchors.ScopeShipped, Key: "Bad Key", Title: "", Kind: "x"})
	got := map[string]string{}
	for _, f := range fields(t, err) {
		got[f.Pointer] = f.Rule()
	}
	for p, want := range map[string]string{"/scope": errs.FieldNotOneOf.String(), "/key": errs.ReasonKey.String(), "/title": errs.FieldRequired.String(), "/kind": errs.FieldNotOneOf.String()} {
		if got[p] != want {
			t.Errorf("%s: %q, want %s (all: %v)", p, got[p], want, got)
		}
	}
	secret := `{"publicKey":{"keys":[{"pem":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"}]}}`
	_, err = s.CreateAnchor(ctx, audit.Actor{}, signatures.AnchorInput{
		Scope: anchors.ScopeInstallation, Key: "k", Title: "K", Kind: anchors.KindPublicKey, Material: json.RawMessage(secret),
	})
	fe := fields(t, err)
	if len(fe) != 1 || fe[0].Rule() != errs.ReasonSecretMaterial.String() || fe[0].Pointer != "/publicKey/keys/0/pem" {
		t.Fatalf("secret material answered %+v", fe)
	}
	_, err = s.CreateAnchor(ctx, audit.Actor{}, signatures.AnchorInput{
		Scope: anchors.ScopeInstallation, Key: "k", Title: "K", Kind: anchors.KindPublicKey, Material: json.RawMessage(`{"other":{}}`),
	})
	if fe := fields(t, err); len(fe) != 1 || fe[0].Code != errs.FieldInvalid {
		t.Fatalf("an unknown member answered %+v", fe)
	}
}

// TestR_SIG_020_TheChecksOfABlock: the kind, a value of 1 to 2,048 bytes, an identity pattern that compiles, an issuer of at most 512
// bytes and only for an identity, and a reason of 1 to 1000 characters.
func TestR_SIG_020_TheChecksOfABlock(t *testing.T) {
	ok := []signatures.BlockInput{
		{Kind: trust.BlockFingerprint, Value: "AB12", Reason: "key leaked"},
		{Kind: trust.BlockIdentity, Value: "https://gitlab.example.com/.+", Issuer: "https://gitlab.example.com", Reason: "r"},
		{Kind: trust.BlockIdentity, Value: strings.Repeat("v", 2048), Issuer: strings.Repeat("i", 512), Reason: "r"},
	}
	for _, in := range ok {
		if err := checkBlock(in); err != nil {
			t.Errorf("%+v refused: %v", in, err)
		}
	}
	long := []struct {
		pointer string
		in      signatures.BlockInput
	}{
		{"/value", signatures.BlockInput{Kind: trust.BlockKeyID, Value: strings.Repeat("ä", 1025), Reason: "r"}},
		{"/issuer", signatures.BlockInput{Kind: trust.BlockIdentity, Value: "v", Issuer: strings.Repeat("ä", 257), Reason: "r"}},
	}
	for _, c := range long {
		if fe := fields(t, checkBlock(c.in)); len(fe) != 1 || fe[0].Pointer != c.pointer || fe[0].Unit != errs.UnitBytes {
			t.Errorf("a long text: %+v, want one refusal in bytes at %s", fe, c.pointer)
		}
	}
	bad := map[string]signatures.BlockInput{
		"/kind":   {Kind: "subject", Value: "v", Reason: "r"},
		"/value":  {Kind: trust.BlockIdentity, Value: "(", Reason: "r"},
		"/issuer": {Kind: trust.BlockKeyID, Value: "v", Issuer: "https://x", Reason: "r"},
		"/reason": {Kind: trust.BlockSerial, Value: "v", Reason: " "},
	}
	for pointer, in := range bad {
		fe := fields(t, checkBlock(in))
		if len(fe) != 1 || fe[0].Pointer != pointer {
			t.Errorf("%+v: %+v, want one refusal at %s", in, fe, pointer)
		}
	}
}

// TestR_SIG_041_TheReplayRefusesWhatIsNoEntry: an entry that does not read is reported malformed before anything is written.
func TestR_SIG_041_TheReplayRefusesWhatIsNoEntry(t *testing.T) {
	ctx := context.Background()
	for name, apply := range map[string]func(context.Context, meta.Tx, journal.Env, journal.Object) (journal.Result, error){
		"removed": replayAnchorRemoved, "updated": replayAnchorUpdated, "blocked": replayBlock, "switch": replaySwitchOff,
	} {
		r, err := apply(ctx, nil, journal.Env{}, journal.Object{Entry: json.RawMessage(`{"projectAnchors":true,"kind":"x","id":-1}`)})
		if err != nil || r.Outcome != journal.Skipped {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
}

// TestJSONPointer: the value at a pointer of a document, with escapes, and nothing for a pointer that names nothing.
func TestJSONPointer(t *testing.T) {
	doc := []byte(`{"dist":{"signatures":[{"keyid":"a"},{"keyid":"b/c~"}]}}`)
	got, err := jsonPointer(doc, "/dist/signatures/1", 1024)
	if err != nil || string(got) != `{"keyid":"b/c~"}` {
		t.Fatalf("pointer: %s, %v", got, err)
	}
	if _, err := jsonPointer(doc, "/dist/signatures/2", 1024); err == nil {
		t.Fatal("an index past the end answered a value")
	}
	if got := int64Array([]int64{3, 1}); got != "{3,1}" {
		t.Fatalf("array %s", got)
	}
}
