package openpgptest

import (
	"bytes"
	"crypto"
	"math/big"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// LongRSA is an RSA key of 8,676 bits, more than an administrator's key for a verification may have (openpgp.MaxUpstreamRSABits), created
// at created, with its armored public key. It is made in about 0.2 s, since its two primes are known ones: 2^4423-1 and 2^4253-1.
func LongRSA(t testing.TB, created time.Time) (public string, key *pgp.Entity) {
	t.Helper()
	mersenne := func(n uint) *big.Int { m := new(big.Int).Lsh(big.NewInt(1), n); return m.Sub(m, big.NewInt(1)) }
	p, q := mersenne(4423), mersenne(4253)
	e, err := pgp.NewEntity("Long key", "", "", &packet.Config{
		Algorithm: packet.PubKeyAlgoRSA, RSABits: p.BitLen() + q.BitLen(), RSAPrimes: []*big.Int{p, q, p, q}, // the key's, then its subkey's
		DefaultHash: crypto.SHA512, Time: func() time.Time { return created },
	})
	if err != nil {
		t.Fatal(err)
	}
	return armored(t, pgp.PublicKeyType, func(w *bytes.Buffer) error { return e.Serialize(w) }), e
}
