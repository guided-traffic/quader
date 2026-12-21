package bad

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
)

// holder keeps keys in a field: a map of slices of pointers.
type holder struct {
	keys map[string][]*ecdsa.PrivateKey
}

func (h holder) count() int { return len(h.keys) }

// sign takes a key as a parameter.
func sign(k ed25519.PrivateKey, msg []byte) []byte { return ed25519.Sign(k, msg) }

// generate makes a key and drops it: the call's result holds it.
func generate() error {
	_, err := rsa.GenerateKey(rand.Reader, 2048)
	return err
}
