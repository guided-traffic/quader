package port

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"

	"example.test/fix/internal/repokeys"
)

// Sign is the data port, which opens the key and signs.
func Sign(k repokeys.SigningKey, key *rsa.PrivateKey, msg []byte) ([]byte, error) {
	sum := sha256.Sum256(msg)
	return rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
}
