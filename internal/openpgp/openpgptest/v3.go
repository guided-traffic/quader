package openpgptest

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"math/big"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// The octets of a version 3 signature packet SignV3 writes (RFC 4880, section 5.2.2): a test changes one to build a packet the reader
// must refuse. Each is an offset into the whole packet, after its three octets of header.
const (
	V3HashedLength = 3 + 1  // 5
	V3Type         = 3 + 2  // 0x00 binary, 0x01 text
	V3KeyID        = 3 + 7  // eight octets
	V3Algorithm    = 3 + 15 // 1, RSA
	V3Hash         = 3 + 16 // the OpenPGP hash ID
	V3HashTag      = 3 + 17 // the left 16 bits of the hash, two octets
)

// RSAPrivate is the fixture key's RSA private key and its public-key packet (version 4, the key ID the fixture's signatures name).
func RSAPrivate(t testing.TB) (*rsa.PrivateKey, *packet.PublicKey) {
	t.Helper()
	ents, err := pgp.ReadArmoredKeyRing(bytes.NewReader(RSASecretArmored(t)))
	if err != nil || len(ents) != 1 {
		t.Fatalf("openpgptest: the fixture key does not read: %v", err)
	}
	priv, ok := ents[0].PrivateKey.PrivateKey.(*rsa.PrivateKey)
	if !ok {
		t.Fatal("openpgptest: the fixture key is no RSA key")
	}
	return priv, ents[0].PrimaryKey
}

// SignV3 makes a version 3 signature packet with the fixture key over data, as openSUSE's and CentOS Stream 9's signers write one: the
// old packet header with two length octets, the hashed length 5, the type (binary 0x00 or text 0x01, whose data is hashed with CRLF
// line endings), the creation time, the issuer key ID, RSA, the hash, the left 16 bits of the digest and the MPI. Quader reads such a
// packet and never makes one (formats/rpm.md Q-RPM-89); the tests make them to check its reader.
func SignV3(t testing.TB, data []byte, typ packet.SignatureType, h crypto.Hash, created time.Time) []byte {
	t.Helper()
	priv, pub := RSAPrivate(t)
	return SignV3With(t, priv, pub.KeyId, data, typ, h, created)
}

// SignV3With is SignV3 with another key and issuer key ID.
func SignV3With(t testing.TB, priv *rsa.PrivateKey, keyID uint64, data []byte, typ packet.SignatureType, h crypto.Hash, created time.Time) []byte {
	t.Helper()
	id, ok := pgp.HashToHashId(h)
	if h == crypto.SHA1 {
		id, ok = 2, true
	}
	if !ok {
		t.Fatalf("openpgptest: no OpenPGP ID of %s", h)
	}
	suffix := make([]byte, 5)
	suffix[0] = byte(typ)
	binary.BigEndian.PutUint32(suffix[1:], uint32(created.Unix())) //nolint:gosec // a test's time between 1970 and 2106
	hasher := h.New()
	if typ == packet.SigTypeText {
		_, _ = pgp.NewCanonicalTextHash(hasher).Write(data)
	} else {
		_, _ = hasher.Write(data)
	}
	_, _ = hasher.Write(suffix)
	digest := hasher.Sum(nil)
	value, err := rsa.SignPKCS1v15(rand.Reader, priv, h, digest)
	if err != nil {
		t.Fatalf("openpgptest: %v", err)
	}
	body := []byte{3, 5}
	body = append(body, suffix...)
	body = binary.BigEndian.AppendUint64(body, keyID)
	body = append(body, byte(packet.PubKeyAlgoRSA), id, digest[0], digest[1])
	// An MPI without leading zeros, as gpg writes it.
	mpi := new(big.Int).SetBytes(value)
	body = binary.BigEndian.AppendUint16(body, uint16(mpi.BitLen())) //nolint:gosec // an RSA key's size
	body = append(body, mpi.Bytes()...)
	pkt := []byte{0x89}
	pkt = binary.BigEndian.AppendUint16(pkt, uint16(len(body))) //nolint:gosec // a signature packet of under a KiB
	return append(pkt, body...)
}
