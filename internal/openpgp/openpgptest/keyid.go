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

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// SignV4KeyID makes a version 4 signature packet of a binary document with the fixture key over data, SHA-256, that names its key by
// the issuer key ID subpacket alone, as a signer of RFC 4880, which knew no issuer fingerprint subpacket, writes one: the creation time
// hashed, the issuer key ID unhashed. The module always writes the fingerprint, so the tests build this packet by hand to check that
// a reader without a key names such a signature by its key ID (formats/rpm.md Q-RPM-90).
func SignV4KeyID(t testing.TB, data []byte, created time.Time) []byte {
	t.Helper()
	priv, pub := RSAPrivate(t)
	// The hashed area: the signature creation time, a subpacket of five octets. The unhashed area: the issuer key ID, nine octets.
	hashed := []byte{5, 2}
	hashed = binary.BigEndian.AppendUint32(hashed, uint32(created.Unix())) //nolint:gosec // a test's time between 1970 and 2106
	unhashed := []byte{9, 16}
	unhashed = binary.BigEndian.AppendUint64(unhashed, pub.KeyId)

	// Version 4, the type, RSA, SHA-256 (8), then the hashed area with its length.
	head := []byte{4, byte(packet.SigTypeBinary), byte(packet.PubKeyAlgoRSA), 8}
	head = binary.BigEndian.AppendUint16(head, uint16(len(hashed))) //nolint:gosec // a few octets
	head = append(head, hashed...)
	trailer := []byte{4, 0xff}
	trailer = binary.BigEndian.AppendUint32(trailer, uint32(len(head))) //nolint:gosec // a few octets
	h := crypto.SHA256.New()
	_, _ = h.Write(data)
	_, _ = h.Write(head)
	_, _ = h.Write(trailer)
	digest := h.Sum(nil)
	value, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest)
	if err != nil {
		t.Fatalf("openpgptest: %v", err)
	}

	body := append([]byte(nil), head...)
	body = binary.BigEndian.AppendUint16(body, uint16(len(unhashed))) //nolint:gosec // a few octets
	body = append(body, unhashed...)
	body = append(body, digest[0], digest[1])
	mpi := new(big.Int).SetBytes(value)
	body = binary.BigEndian.AppendUint16(body, uint16(mpi.BitLen())) //nolint:gosec // an RSA key's size
	body = append(body, mpi.Bytes()...)
	pkt := []byte{0x89}
	pkt = binary.BigEndian.AppendUint16(pkt, uint16(len(body))) //nolint:gosec // a signature packet of under a KiB
	return append(pkt, body...)
}

// ArmorSignature wraps signature packets in an armored PGP SIGNATURE block, as a client posts or an upstream serves one.
func ArmorSignature(t testing.TB, packets []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, "PGP SIGNATURE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(packets); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), '\n')
}
