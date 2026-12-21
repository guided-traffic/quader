package bad

import (
	"crypto"

	"example.test/fix/internal/openpgp"
	"example.test/fix/internal/repokeys"
)

func first(ks []repokeys.SigningKey) []byte { return ks[0].Secret }

var opened *openpgp.Key

// Port hands the format signers: one directly, and inside a struct of a slice.
type Port interface {
	Signer() (crypto.Signer, error)
	Keys() ([]Named, error)
	PublicKey() ([]byte, error)
}

// Named is a signer with its name.
type Named struct {
	Name string
	Key  crypto.Signer
}

// Opened carries a key's bytes across the port.
type Opened struct {
	Fingerprint string
	Secret      []byte
}
