package hex

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// custody is the custody as the port reads it: the repository's signers, each secret a fresh copy, kept to see that the port clears it.
type custody struct {
	keys   []*rsa.PrivateKey
	handed [][]byte
}

func (c *custody) List(context.Context, int64) (repokeys.Listing, error) {
	return repokeys.Listing{}, nil
}

func (c *custody) Signers(context.Context, int64) ([]repokeys.SigningKey, error) {
	var out []repokeys.SigningKey
	for _, k := range c.keys {
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return nil, err
		}
		secret := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		c.handed = append(c.handed, secret)
		out = append(out, repokeys.SigningKey{Secret: secret})
	}
	return out, nil
}

func publicPEM(t *testing.T, k *rsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// TestR_HEX_006_ThePortSignsARegistryResourceAsTheKeyDid: the data port's SignRegistry gives the registry file the bytes the format made
// when it held the key (registry.Build with the key itself: RSA PKCS #1 v1.5 is deterministic), signs with the primary alone, clears
// every secret the custody opened, and signs nothing for a pem of another key or a repository without a key (Q-ARCH-1503, Q-HEX-117).
// Two RSA keys of 2048 bits made in the test, a payload of 30 bytes; about 0.2 s.
func TestR_HEX_006_ThePortSignsARegistryResourceAsTheKeyDid(t *testing.T) {
	primary, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	next, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ctx, payload := context.Background(), []byte("the payload of a registry file")
	c := &custody{keys: []*rsa.PrivateKey{primary, next}}
	st := &Store{o: Options{Keys: c}}

	sig, err := st.SignRegistry(ctx, 1, publicPEM(t, primary), payload)
	if err != nil {
		t.Fatal(err)
	}
	before, err := registry.Build(payload, primary)
	if err != nil {
		t.Fatal(err)
	}
	if after := registry.File(payload, sig); !bytes.Equal(after, before) {
		t.Fatal("the file signed through the port differs from the file the key itself signed")
	}
	for i, s := range c.handed {
		if !bytes.Equal(s, make([]byte, len(s))) {
			t.Errorf("secret %d was not cleared", i)
		}
	}

	if _, err := st.SignRegistry(ctx, 1, publicPEM(t, next), payload); !errors.Is(err, rows.ErrSigningKeyChanged) {
		t.Errorf("a pem of another key: %v, want ErrSigningKeyChanged", err)
	}
	st = &Store{o: Options{Keys: &custody{}}}
	if _, err := st.SignRegistry(ctx, 1, publicPEM(t, primary), payload); !errors.Is(err, rows.ErrNoSigningKey) {
		t.Errorf("no key: %v, want ErrNoSigningKey", err)
	}
}
