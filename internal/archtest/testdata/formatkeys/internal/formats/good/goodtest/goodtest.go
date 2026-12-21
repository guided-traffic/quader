package goodtest

import (
	"crypto/rand"
	"crypto/rsa"
)

// Key is a test double's key, which signs its fixtures.
func Key() *rsa.PrivateKey {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	return k
}
