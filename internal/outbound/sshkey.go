package outbound

import (
	"crypto/rsa"
	"errors"

	"golang.org/x/crypto/ssh"
)

// The reasons [ParseSSHKey] refuses a private key for; each reads as the end of a sentence about the key.
var (
	ErrSSHKeyPassphrase = errors.New("must not be protected by a passphrase: Quader signs in without one")
	ErrSSHKeyUnreadable = errors.New("is no private key in the form of OpenSSH or PEM")
	ErrSSHKeyWeak       = errors.New("is an RSA key of fewer than 2048 bits: use an Ed25519 key, or RSA from 2048 bits")
)

// minSSHRSABits is the shortest RSA key Quader signs in with, the floor of every RSA key it takes; a shorter one is refused with
// [errs.ReasonWeakKey].
const minSSHRSABits = 2048

// ParseSSHKey reads a private key Quader signs in with over SSH, a remote's own or a location's (formats/terraform.md Q-TF-790): Ed25519,
// ECDSA, or RSA from 2048 bits.
func ParseSSHKey(v []byte) (ssh.Signer, error) {
	raw, err := ssh.ParseRawPrivateKey(v)
	var locked *ssh.PassphraseMissingError
	if errors.As(err, &locked) {
		return nil, ErrSSHKeyPassphrase
	}
	if err != nil {
		return nil, ErrSSHKeyUnreadable
	}
	if k, ok := raw.(*rsa.PrivateKey); ok && k.N.BitLen() < minSSHRSABits {
		return nil, ErrSSHKeyWeak
	}
	s, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return nil, ErrSSHKeyUnreadable
	}
	return s, nil
}

// rsaSHA2 are the signature algorithms of an RSA key over SSH, the host's or Quader's: never ssh-rsa, which signs with SHA-1.
func rsaSHA2() []string { return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256} }

// withoutSHA1 is s, held to SHA-2 where its key is an RSA key: against a host that announces no such algorithm the sign-in fails
// instead of falling back to SHA-1.
func withoutSHA1(s ssh.Signer) (ssh.Signer, error) {
	if s.PublicKey().Type() != ssh.KeyAlgoRSA {
		return s, nil
	}
	as, ok := s.(ssh.AlgorithmSigner)
	if !ok {
		return nil, errors.New("the RSA key's signer cannot choose its algorithm")
	}
	return ssh.NewSignerWithAlgorithms(as, rsaSHA2())
}
