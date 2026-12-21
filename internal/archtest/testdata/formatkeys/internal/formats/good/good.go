package good

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
)

// signWith signs through a crypto.Signer, which is no key type, and checks with the public part.
func signWith(s crypto.Signer, msg []byte) ([]byte, error) {
	sum := sha256.Sum256(msg)
	sig, err := s.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		return nil, err
	}
	if pub, ok := s.Public().(*rsa.PublicKey); ok {
		err = rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig)
	}
	return sig, err
}

func verify(pub ed25519.PublicKey, msg, sig []byte) bool { return ed25519.Verify(pub, msg, sig) }

// Port hands the format the signers its writer takes: an allowed method.
type Port interface {
	Signers() ([]crypto.Signer, error)
	Sign(payload []byte) ([]byte, error)
}
