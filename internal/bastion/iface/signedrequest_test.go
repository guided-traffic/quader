package iface_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_AUTH_050_ABastionReadsTheFormOfASignedTokenRequest: the form a Bastion passes to the main installation's token service is
// the value an ed25519 key of Ollama signs (identity-and-authentication.md R-AUTH-050 step 1, Q-BAS-563); another algorithm, a
// signature of another length, a scheme and a value without its colon are refused.
func TestR_AUTH_050_ABastionReadsTheFormOfASignedTokenRequest(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	blob := base64.StdEncoding.EncodeToString(sp.Marshal())
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte("GET,https://packages.example.com/v2/_token?ts=1,x")))
	if !iface.SignedTokenRequestWellFormed(blob + ":" + sig) {
		t.Fatal("a value Ollama signs is refused")
	}
	other := base64.StdEncoding.EncodeToString(append([]byte("\x00\x00\x00\x07ssh-rsa"), make([]byte, 40)...))
	for _, v := range []string{other + ":" + sig, blob + ":" + sig[:40], "Bearer " + blob + ":" + sig, blob + sig, blob + ":", ":" + sig} {
		if iface.SignedTokenRequestWellFormed(v) {
			t.Errorf("%q is accepted", v)
		}
	}
}
