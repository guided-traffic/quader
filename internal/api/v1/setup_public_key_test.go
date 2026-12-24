package v1

import (
	"context"
	"os"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// TestR_HEX_022_TheSetupWritesThePrimaryKey: a format whose snippets name the public key gets the repository's primary key, never the
// next one; a format whose snippets do not name it, a repository without a primary key and a server without a custody get none. The
// key list answers the fingerprint Mix prints beside the custody's for a key of the kind rsa. Fakes, microseconds.
func TestR_HEX_022_TheSetupWritesThePrimaryKey(t *testing.T) {
	pem, err := os.ReadFile("../../formats/hex/registry/testdata/public_key.pem")
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeCustody{keys: []repokeys.Key{
		{Kind: repokeys.KindRSA, State: repokeys.StateNext, PublicKey: "next"},
		{Kind: repokeys.KindRSA, State: repokeys.StatePrimary, PublicKey: string(pem)},
	}}
	s := signingKeysServer(c)
	ctx := context.Background()
	named := []formats.SetupTemplate{{Template: "<<\"{{.PublicKey}}\">>"}}
	if got := s.setupPublicKey(ctx, named, nil, 7); got != string(pem) {
		t.Errorf("the key of a template that names it = %q", got)
	}
	if got := s.setupPublicKey(ctx, nil, []formats.GuideSection{{Markdown: "{{.PublicKey}}"}}, 7); got != string(pem) {
		t.Errorf("the key of a guide that names it = %q", got)
	}
	if got := s.setupPublicKey(ctx, []formats.SetupTemplate{{Template: "{{.RegistryURL}}"}}, nil, 7); got != "" {
		t.Errorf("a template that does not name the key got %q", got)
	}
	c.keys = c.keys[:1]
	if got := s.setupPublicKey(ctx, named, nil, 7); got != "" {
		t.Errorf("a repository without a primary key gave %q", got)
	}
	if got := signingKeysServer(nil).setupPublicKey(ctx, named, nil, 7); got != "" {
		t.Errorf("a server without a custody gave %q", got)
	}
	rep := signingKeyRep(repokeys.Key{Kind: repokeys.KindRSA, PublicKey: string(pem)}, true)
	if rep.SshFingerprint == nil || *rep.SshFingerprint != "SHA256:O1LOYhHFW4kcrblKAxROaDEzLD8bn1seWbe5tq8TRsk" {
		t.Errorf("the key's fingerprint in Mix's form = %v", rep.SshFingerprint)
	}
	if rep := signingKeyRep(repokeys.Key{Kind: "openpgp", PublicKey: string(pem)}, true); rep.SshFingerprint != nil {
		t.Errorf("an OpenPGP key has Mix's fingerprint %q", *rep.SshFingerprint)
	}
}
