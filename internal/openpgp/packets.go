package openpgp

import (
	"bytes"
	"crypto"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	pgperrors "github.com/ProtonMail/go-crypto/openpgp/errors"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// The signature packets Quader reads (formats/rpm.md Q-RPM-89): versions 4 and 6 through the module, version 3 (RFC 4880, section
// 5.2.2) here, since the module refuses it as RFC 9580 allows. Two distributions still sign with version 3: openSUSE its repomd.xml and
// its packages' headers, CentOS Stream 9 its packages' headers. Quader never makes one. A version 3 packet is read into the module's Signature, so that this
// package's verification and the OpenPGP check of artifacts (internal/signatures/scheme/openpgp) verify every version with the module's
// code: its trailer is the signature type and the creation time (HashSuffix), its issuer a key ID alone (IssuerKeyId).
//
// A version 3 packet is read only as a document's signature (binary or text), only of RSA (algorithm 1), and only of a hash the module
// reads in a version 4 packet; it names only a version 4 key ([Issued]). A version 3 key is never read: its key ID and fingerprint rest
// on the low bits of its modulus and on MD5, and the module refuses it.

// tagSignature is the packet tag of a signature packet.
const tagSignature = 2

// The fixed part of a version 3 signature packet: version, hashed length (5), type, creation time (4), key ID (8), public-key algorithm,
// hash algorithm, the left 16 bits of the hash.
const (
	v3Fixed        = 19
	v3HashedLength = 5
)

// maxMPIBits bounds the MPI of a version 3 signature: a 16384-bit RSA key, four times the largest key an upstream signs with today.
const maxMPIBits = 16384

// maxNotationName bounds the bytes of a notation's name a refusal repeats.
const maxNotationName = 64

// ReadSignature reads one signature packet, its header included, and nothing after it: a version 4 or 6 packet as the module reads it, a
// version 3 packet as described above. Its errors are the module's: [pgperrors.StructuralError] for bytes that are no signature packet,
// [pgperrors.UnsupportedError] for a version, a public-key algorithm, a type or a hash it does not read ("hash function …" for the hash),
// and for a notation its signer marked critical.
func ReadSignature(raw []byte) (*packet.Signature, error) {
	r := bytes.NewReader(raw)
	op, err := packet.NewOpaqueReader(r).Next()
	if err != nil {
		return nil, pgperrors.StructuralError("the bytes are no OpenPGP packet")
	}
	if r.Len() != 0 {
		return nil, pgperrors.StructuralError("bytes follow the signature packet")
	}
	return signatureOf(op)
}

// signatureOf reads an opaque packet as a signature packet of version 3, 4 or 6. A packet with a critical notation is not read (RFC 9580,
// section 5.2.3.24): it is a condition of the signer, and Quader knows no notation. The module refuses an unknown critical subpacket
// type and leaves a critical notation to its caller (Q-SIG-1250).
func signatureOf(op *packet.OpaquePacket) (*packet.Signature, error) {
	if op.Tag != tagSignature {
		return nil, pgperrors.StructuralError(fmt.Sprintf("a packet of tag %d is no signature", op.Tag))
	}
	if len(op.Contents) > 0 && op.Contents[0] == 3 {
		return readV3(op.Contents)
	}
	p, err := op.Parse()
	if err != nil {
		return nil, err
	}
	sig, ok := p.(*packet.Signature)
	if !ok {
		return nil, pgperrors.StructuralError("the packet is no signature")
	}
	if sig.Version != 4 && sig.Version != 6 {
		return nil, pgperrors.UnsupportedError(fmt.Sprintf("signature packet version %d", sig.Version))
	}
	for _, n := range sig.Notations {
		if n.IsCritical {
			return nil, pgperrors.UnsupportedError(fmt.Sprintf("a critical notation %q, which Quader does not know", n.Name[:min(len(n.Name), maxNotationName)]))
		}
	}
	return sig, nil
}

// readV3 reads the body of a version 3 signature packet.
func readV3(body []byte) (*packet.Signature, error) {
	if len(body) < v3Fixed+2 {
		return nil, pgperrors.StructuralError("a version 3 signature packet ends early")
	}
	if body[1] != v3HashedLength {
		return nil, pgperrors.StructuralError(fmt.Sprintf("a version 3 signature's hashed part is %d octets, not 5", body[1]))
	}
	typ := packet.SignatureType(body[2])
	if typ != packet.SigTypeBinary && typ != packet.SigTypeText {
		return nil, pgperrors.UnsupportedError(fmt.Sprintf("a version 3 signature of type %#x: only a document's signature is read", uint8(typ)))
	}
	algo := packet.PublicKeyAlgorithm(body[15])
	if algo != packet.PubKeyAlgoRSA {
		return nil, pgperrors.UnsupportedError(fmt.Sprintf("a version 3 signature of public-key algorithm %d: only RSA is read", uint8(algo)))
	}
	h, ok := v3Hash(body[16])
	if !ok {
		// The module's words for a hash it does not read, so that a caller classifies both versions alike.
		return nil, pgperrors.UnsupportedError(fmt.Sprintf("hash function %d", body[16]))
	}
	sig, err := readMPI(body[v3Fixed:])
	if err != nil {
		return nil, err
	}
	keyID := binary.BigEndian.Uint64(body[7:15])
	return &packet.Signature{
		Version:      3,
		SigType:      typ,
		PubKeyAlgo:   algo,
		Hash:         h,
		HashSuffix:   bytes.Clone(body[2:7]),
		HashTag:      [2]byte{body[17], body[18]},
		CreationTime: time.Unix(int64(binary.BigEndian.Uint32(body[3:7])), 0),
		IssuerKeyId:  &keyID,
		RSASignature: sig,
	}, nil
}

// v3Hash is the hash of an OpenPGP hash ID that the module reads in a version 4 signature: SHA-1, SHA-224 to SHA-512, SHA3-256 and
// SHA3-512. MD5 and RIPEMD-160 are not among them.
func v3Hash(id byte) (crypto.Hash, bool) {
	const sha1ID = 2
	if id == sha1ID {
		return crypto.SHA1, true
	}
	return pgp.HashIdToHash(id)
}

// readMPI reads the one MPI that is the rest of a version 3 RSA signature packet.
func readMPI(b []byte) (mpi, error) {
	bits := int(binary.BigEndian.Uint16(b))
	if bits == 0 || bits > maxMPIBits || len(b)-2 != (bits+7)/8 {
		return mpi{}, pgperrors.StructuralError("a version 3 signature's RSA value is not one MPI of the packet's rest")
	}
	return mpi{encoded: bytes.Clone(b)}, nil
}

// mpi is the module's encoding.Field of an MPI, which the module does not export: its encoded form, the 16-bit bit count first.
type mpi struct{ encoded []byte }

func (m mpi) Bytes() []byte         { return m.encoded[2:] }
func (m mpi) BitLength() uint16     { return binary.BigEndian.Uint16(m.encoded) }
func (m mpi) EncodedBytes() []byte  { return m.encoded }
func (m mpi) EncodedLength() uint16 { return uint16(len(m.encoded)) } //nolint:gosec // at most 2 + maxMPIBits/8 octets
func (m mpi) ReadFrom(io.Reader) (int64, error) {
	return 0, errors.New("openpgp: a version 3 signature's MPI is read once, with its packet")
}

// Issued reports whether pk is the key sig names: the module's check of the issuer fingerprint, or of the key ID where the packet names
// no fingerprint; a version 3 packet names a version 4 key only.
func Issued(sig *packet.Signature, pk *packet.PublicKey) bool {
	if sig.Version == 3 && pk.Version != 4 {
		return false
	}
	return sig.CheckKeyIdOrFingerprint(pk)
}

// ErrHashTag reports a digest whose first two octets are not the hash tag the signature packet carries: the data is not what was
// signed, decided without the public-key check.
var ErrHashTag = errors.New("openpgp: the digest does not begin with the signature's hash tag")

// VerifyDigest verifies sig, made by pk, against digest: the hash of the signed data followed by sig.HashSuffix (a version 6 packet's
// salt first), computed once by the caller. pk must be the key sig names ([Issued]); the digest's first two octets must be the packet's
// hash tag (ErrHashTag), checked before the public-key algorithm runs; then the module verifies the signature value. It takes no stance
// on the hash, the key's validity or the time: the callers' rules decide those.
func VerifyDigest(pk *packet.PublicKey, sig *packet.Signature, digest []byte) error {
	if !Issued(sig, pk) {
		return errors.New("openpgp: the key is not the signature's issuer")
	}
	if len(digest) != sig.Hash.Size() || digest[0] != sig.HashTag[0] || digest[1] != sig.HashTag[1] {
		return ErrHashTag
	}
	return pk.VerifySignature(storedDigest{sum: digest}, sig)
}

// storedDigest is a hash.Hash whose sum is a digest computed before: the module's verification writes the trailer into the hash it is
// handed and takes its sum, so a hash whose sum is the digest makes it verify the digest without the data. What is written is dropped.
type storedDigest struct{ sum []byte }

func (h storedDigest) Write(p []byte) (int, error) { return len(p), nil }
func (h storedDigest) Sum(b []byte) []byte         { return append(b, h.sum...) }
func (h storedDigest) Reset()                      {}
func (h storedDigest) Size() int                   { return len(h.sum) }
func (h storedDigest) BlockSize() int              { return 64 }

var _ hash.Hash = storedDigest{}
